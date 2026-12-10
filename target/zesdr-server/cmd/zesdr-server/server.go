//
// server.go: the server's start, its goroutines and its stop
//
// Copyright (c) 2026 Milosch Meriac <meriac@bitqan.ae>
//    developed at Bitqan Systems Design (bitqan.ae)
//         From Idea to Manufacturable Product
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0
//

// The server's start, in its order: the
// memory locked in RAM before anything else, so that the stop needs
// nothing of a card that is gone (ARCH-117), the radio's lock (ARCH-094), the
// chip held in reset (ARCH-108), the register blocks with their address check
// and the port held in reset (ARCH-043), the options, the Unix sockets (a
// stale one removed first, as the lock shows that no other server runs), the
// state on the card and in the board's store, then the goroutines. The stop,
// at SIGTERM or SIGINT, needs nothing of the card and ends within the
// launcher's grace (ARCH-117): the writes ended, no connection taken, the
// sockets' files removed, the lease ended as a release ends it and the radio
// off, the connections closed; what is left of it then is cut stopBound after
// the signal. SIGHUP is ignored.

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"zesdr-server/api"
	"zesdr-server/internal/auth"
	"zesdr-server/internal/clock"
	"zesdr-server/internal/config"
	"zesdr-server/internal/control"
	"zesdr-server/internal/radio/chip"
	"zesdr-server/internal/radio/downmix"
	"zesdr-server/internal/radio/iq"
	radionet "zesdr-server/internal/radio/net"
	"zesdr-server/internal/radio/port"
	"zesdr-server/internal/radio/rxtx"
	"zesdr-server/internal/radio/selftest"
	"zesdr-server/internal/radio/spectrum"
	"zesdr-server/internal/regs"
	"zesdr-server/internal/transport"
	"zesdr-server/internal/web"
	"zesdr-server/internal/xadc"
)

// socketMode is the Unix socket file's mode: its group's, zesdr, the
// server's own group in its container (ARCH-111).
const socketMode = 0o660

// stopBound is the time from the signal after which the stop's rest is cut
// and the process ends, within zesdr-launch's grace at a card's removal
// (ARCH-117).
const stopBound = 2 * time.Second

// usageError is an option or a variable the server does not take.
type usageError struct{ error }

// serve runs the server until SIGTERM or SIGINT. flags are its options,
// parsed is their parse's error, judged once the chip is held. Returns
// nil after a stop, or the error that ended the start: a usageError for
// the options.
func serve(flags *config.ServerFlags, parsed error) error {
	// Every page mapped now, the whole binary's, read in from the card and
	// locked in RAM, before anything else (ARCH-117); a failure is judged
	// once the chip is held, as the options are.
	locked := syscall.Mlockall(syscall.MCL_CURRENT)

	// The radio's lock (ARCH-094).
	board, err := regs.OpenBoard()
	if err != nil {
		return err
	}
	defer board.Close()

	// The chip held in reset (ARCH-108), then the registers checked and
	// the port held in reset (ARCH-043).
	bus, err := chip.Board()
	if err != nil {
		return err
	}
	radio, err := port.New(port.Hardware{Bus: bus, Space: board,
		Linux: netip.AddrPortFrom(radionet.Address(regs.NetLinuxIp), 0),
		SDR:   netip.AddrPortFrom(radionet.Address(regs.NetSdrIp), 0)})
	if err != nil {
		return err
	}

	// The memory's lock, which the container's RLIMIT_MEMLOCK allows
	// (ARCH-117), then the options and the environment (ARCH-101).
	if locked != nil {
		return fmt.Errorf("the memory not locked in RAM (config.json's RLIMIT_MEMLOCK): %w", locked)
	}
	if parsed != nil {
		return usageError{parsed}
	}
	addresses, err := flags.Resolve(os.LookupEnv)
	if err != nil {
		return usageError{err}
	}

	// The radio's packages registered, so that their watchers are in
	// place; then the radio powered up in full and down again before the
	// sockets open, the switch-off after a boot, which also ends what a
	// server that died left bound or running (ARCH-108, ARCH-115,
	// ARCH-116). A signal cancels the power-up and ends the start once the
	// radio is down; a power-up that fails is logged, the chip held, and
	// the server serves all the same.
	registry := register(radio, xadc.New(xadc.Devices))
	starting, started := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	if err := radio.PowerUp(starting); err != nil {
		slog.Error("the radio's first power-up failed", "error", err)
	}
	stopped := starting.Err() != nil
	started()
	radio.PowerDown()
	if stopped {
		return nil
	}

	// The Unix sockets, then the web's: the TLS WebSocket's addresses and
	// port 80 beside each.
	var listeners []*net.UnixListener
	var tlsAddresses []config.Address
	defer func() {
		for _, l := range listeners {
			l.Close()
		}
	}()
	for _, address := range addresses.Listen {
		if !address.IsUnix() {
			tlsAddresses = append(tlsAddresses, address)
			continue
		}
		l, err := listenUnix(address.Value)
		if err != nil {
			return err
		}
		listeners = append(listeners, l)
	}
	webListeners, err := listenWeb(tlsAddresses)
	if err != nil {
		return err
	}
	defer webListeners.close()

	// The state on the card, in the store and in memory, and the clock
	// that tokens are judged by.
	paths := config.NewPaths(config.CardDirectory, config.StoreDirectory, config.MemoryDirectory)
	var ctl *control.Control
	clk := clock.New(addresses.NTP, paths, func(e *api.ClockEvent) {
		ctl.Event(&api.Event{Event: &api.Event_Clock{Clock: e}})
	})
	store := auth.NewStore(paths, clk)
	host, err := os.Hostname()
	if err != nil {
		return err
	}
	pair, digest, err := certificate(store, host)
	if err != nil {
		return err
	}

	// The lease, its radio and the radio's packages, the session's beside
	// them; the transports and the web.
	registerSession(registry, store, clk)
	ctl = control.New(radio, registry, clk)
	srv := transport.New(ctl, store, digest, version, host)
	// The proxied prefixes, as web takes them (ARCH-140).
	proxies := make([]web.Proxy, len(addresses.Proxies))
	for i, p := range addresses.Proxies {
		proxies[i] = web.Proxy{Prefix: p.Prefix, Target: p.Target}
	}
	w, err := newWeb(webListeners, web.Config{Store: store, API: srv, Certificate: pair, WWW: addresses.WWW,
		Pages: config.DefaultPages, Overrides: paths.Pages, Board: host, Proxies: proxies})
	if err != nil {
		ctl.Stop()
		return err
	}
	run(ctl, srv, clk, paths, listeners, w, webListeners)
	return nil
}

// register returns the registry of the radio's packages' handlers, each
// package's entry called in a fixed order, once the
// registry knows what the build has (ARCH-131); status reads the FPGA's
// sensors from fpga (ARCH-133).
func register(p *port.Port, fpga *xadc.XADC) *control.Registry {
	r := control.NewRegistry()
	r.Features(p.Blocks().Feature.Has)
	p.Register(r)
	rxtx.Register(r, p, fpga)
	radionet.Register(r, p)
	iq.Register(r, p)
	downmix.Register(r, p)
	spectrum.Register(r, p)
	selftest.Register(r, p)
	return r
}

// run starts the clock's goroutine and the listeners', the web's among
// them when w is not nil, and at SIGTERM or SIGINT stops them in the
// order ARCH-117 gives: the writes to paths' directory ended, the
// listeners closed, the lease ended and the radio off, the connections
// closed; then the web, the transports and the clock, given until
// stopBound after the signal. It returns at their end or at that bound.
func run(ctl *control.Control, srv *transport.Server, clk *clock.Clock, paths config.Paths,
	listeners []*net.UnixListener, w *web.Server, webListeners *webListeners) {
	// The signals.
	signal.Ignore(syscall.SIGHUP)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	// The goroutines; a listener that fails stops the server.
	var wg sync.WaitGroup
	wg.Go(func() { clk.Run(ctx) })
	for _, l := range listeners {
		wg.Go(func() {
			if err := srv.ServeUnix(l); err != nil {
				slog.Error("zesdr-server: the Unix socket fails", "error", err)
				stop()
			}
		})
	}
	serveWeb(&wg, w, webListeners, stop)
	slog.Info("zesdr-server: serving", "version", version)

	// The stop: nothing more written to the card, no connection taken,
	// then the lease and the radio, which nothing cuts.
	<-ctx.Done()
	bound, cancel := context.WithTimeout(context.Background(), stopBound)
	defer cancel()
	slog.Info("zesdr-server: stopping")
	paths.Close()
	for _, l := range listeners {
		l.Close()
	}
	webListeners.close()
	ctl.Stop()

	// The rest, until the bound: the web's handlers, the connections'
	// ends, the goroutines.
	rest := make(chan struct{})
	go func() {
		defer close(rest)
		stopWeb(bound, w)
		srv.Close()
		wg.Wait()
	}()
	select {
	case <-rest:
	case <-bound.Done():
		slog.Warn("zesdr-server: the stop cut short", "after", stopBound)
	}
}

// listenUnix listens on the Unix socket at path, mode socketMode, its file
// removed when the listener closes. A socket left there by a server that
// died is removed first; any other file there refuses the start.
func listenUnix(path string) (*net.UnixListener, error) {
	// A stale socket removed.
	info, err := os.Lstat(path)
	switch {
	case err == nil && info.Mode().Type() != os.ModeSocket:
		return nil, fmt.Errorf("%s is there and is no socket", path)
	case err == nil:
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}

	// The socket, its mode set before it is served.
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, socketMode); err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}
