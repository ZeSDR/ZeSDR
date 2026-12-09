//
// web.go: the web server's start and stop in the server's wiring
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

// The web's part of the start and the stop: its sockets bound with the others,
// each address of the TLS WebSocket on HTTPS and port 80 once per host among
// them for the redirect (ARCH-100); the TLS certificate made or read in the
// board's store, its fingerprint written on the console at every start
// (ARCH-110, ARCH-135), and its digest handed to transport, which a key's
// challenge covers (ARCH-105); the web server served on its listeners until
// the stop.

package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"log/slog"
	"net"
	"slices"
	"sync"

	"zesdr-server/internal/auth"
	"zesdr-server/internal/config"
	"zesdr-server/internal/web"
)

// redirectPort is plain HTTP's port, which only redirects (ARCH-100).
const redirectPort = "80"

// webListeners are the web's sockets: HTTPS's, and the redirect's beside
// each.
type webListeners struct {
	https, redirect []net.Listener
	// port is the first HTTPS listener's port, which the redirect names.
	port string
}

// listenWeb binds each of addresses, the TLS WebSocket's HOST:PORT, and
// port 80 once per host among them; on an error, what it bound is closed.
func listenWeb(addresses []config.Address) (*webListeners, error) {
	l := &webListeners{}

	// HTTPS, the redirect naming the first one's port.
	for _, address := range addresses {
		https, err := net.Listen("tcp", address.Value)
		if err != nil {
			l.close()
			return nil, err
		}
		l.https = append(l.https, https)
		if l.port == "" {
			_, l.port, _ = net.SplitHostPort(https.Addr().String())
		}
	}

	// Port 80, once per host.
	for _, address := range redirectAddresses(addresses) {
		redirect, err := net.Listen("tcp", address)
		if err != nil {
			l.close()
			return nil, err
		}
		l.redirect = append(l.redirect, redirect)
	}
	return l, nil
}

// redirectAddresses returns port 80 of each host of addresses, the TLS
// WebSocket's HOST:PORT, once per host, in their order.
func redirectAddresses(addresses []config.Address) []string {
	var redirects []string
	for _, address := range addresses {
		host, _, _ := net.SplitHostPort(address.Value)
		redirect := net.JoinHostPort(host, redirectPort)
		if !slices.Contains(redirects, redirect) {
			redirects = append(redirects, redirect)
		}
	}
	return redirects
}

// close closes every listener.
func (l *webListeners) close() {
	for _, listener := range append(l.https, l.redirect...) {
		listener.Close()
	}
}

// certificate returns the TLS certificate of board's .local name from the
// board's store, made at its first start, and its digest, whose fingerprint
// it writes on the console.
func certificate(store *auth.Store, board string) (tls.Certificate, [sha256.Size]byte, error) {
	pair, digest, err := store.Certificate(board)
	if err == nil {
		slog.Info("zesdr-server: the TLS certificate", "name", board+".local", "sha256", hex.EncodeToString(digest[:]))
	}
	return pair, digest, err
}

// newWeb returns the web server of c, the redirect naming l's HTTPS port;
// nil, and no web root opened, when l has no listener.
func newWeb(l *webListeners, c web.Config) (*web.Server, error) {
	if len(l.https) == 0 {
		return nil, nil
	}
	c.HTTPSPort = l.port
	return web.New(c)
}

// stopWeb closes w, its listeners among them, its handlers under way given
// until ctx ends; w nil does nothing.
func stopWeb(ctx context.Context, w *web.Server) {
	if w != nil {
		w.Close(ctx)
	}
}

// serveWeb serves w on l's listeners, each on a goroutine of wg, until
// w is closed; a listener that fails calls stop. w nil serves nothing.
func serveWeb(wg *sync.WaitGroup, w *web.Server, l *webListeners, stop func()) {
	if w == nil {
		return
	}
	for _, listener := range l.https {
		wg.Go(func() { webFailed(w.ServeHTTPS(listener), stop) })
	}
	for _, listener := range l.redirect {
		wg.Go(func() { webFailed(w.ServeRedirect(listener), stop) })
	}
}

// webFailed logs a web listener's error, if any, and calls stop then.
func webFailed(err error, stop func()) {
	if err != nil && !errors.Is(err, net.ErrClosed) {
		slog.Error("zesdr-server: the web fails", "error", err)
		stop()
	}
}
