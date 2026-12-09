//
// port.go: the data port: the radio made from its hardware, and its changes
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

// The radio's hardware is handed over at start: the board's devices, or
// stand-ins that take their place. The Port
// keeps the chip's driver, the register blocks, the mode init set and the
// watchers by which the radio's packages follow each other's changes, and
// hands them to the packages above. Everything but TransmitOff runs on the
// radio's worker, or at the server's start before the worker runs, so that its
// state needs no lock of its own; the enable lock guards rfic_enable alone.

package port

import (
	"net/netip"
	"sync"
	"time"

	"zesdr-server/api"
	"zesdr-server/internal/radio/chip"
	"zesdr-server/internal/regs"
)

// Hardware is what the radio is made of.
type Hardware struct {
	// Bus is the AD9361's SPI port and its control lines.
	Bus chip.Bus
	// Space is the gateware's register blocks.
	Space regs.Space
	// Linux is Linux's end of the on-board link, where the server's own
	// sockets are; SDR is the slots' end, the gateware's. A port of 0 is
	// the slot's own, as `slot N linux PORT` binds it (192.0.2.1 and
	// 192.0.2.2 on the board); the stand-in gives ports of its own.
	Linux, SDR netip.AddrPort
}

// Change is what the radio's packages tell each other (Notify, Watch).
type Change int

// The changes.
const (
	// ChangeRxTuned: the receive LO or a rate set (rxtx).
	ChangeRxTuned Change = iota
	// ChangeReceiveOff: receive about to be switched off (port).
	ChangeReceiveOff
	// ChangeTransmitOff: transmit switched off at a holder's loss
	// (port's TransmitLost).
	ChangeTransmitOff
	// ChangeChipReset: reset, init, enable reset: the driver's state about
	// to go (port).
	ChangeChipReset
	// ChangeLeaseEnding: every end of a lease, first: what sends packets
	// stops, the packet under way waited out (port's PowerDown).
	ChangeLeaseEnding
	// ChangeLeaseEnd: every end of a lease, then: what the holder bound
	// ends, the slots among it (port's PowerDown).
	ChangeLeaseEnd
)

// Port is the data port, the chip and the enable lock.
type Port struct {
	chip   *chip.Chip
	blocks *regs.Blocks
	// linux and sdr are the on-board link's ends (Hardware's).
	linux, sdr netip.AddrPort
	// changed is the last change of what the chip receives or sends: a
	// setting, a direction switched on (REQ-RAD-008).
	changed time.Time
	// enable is held by every write of rfic_enable and rfic_apply
	// (ARCH-107).
	enable sync.Mutex
	// clockMaxHz is the fastest DATA_CLK the build is timed for, read at
	// New (ARCH-029).
	clockMaxHz uint32
	// mode is init's, MODE_UNSPECIFIED while the driver is not set up;
	// rx and tx its channels in 1R1T, 0 in 2R2T.
	mode   api.Mode
	rx, tx uint32
	// watchers run at every Notify, in the order they were added.
	watchers []func(Change)
	// words, errors and frameErrors are the test's counts, counted from
	// the gateware's clear at its start; turnSlips counts from the last
	// power-up (PowerUp).
	words, errors, frameErrors, turnSlips Count
	// stale holds the counts the registers held at a test's start, the
	// last test's; cleared tells that the gateware has cleared them since
	// (ReadTest).
	stale   testRaw
	cleared bool
}

// New opens the register blocks (regs.Open, with the address check),
// reads the build's fastest DATA_CLK, makes the chip and holds the chip
// and the port in reset. Returns the Port, or the error of a block, of a
// build that names no fastest DATA_CLK (ARCH-029) or of the chip's reset
// line; nothing is left open then, and the chip stays in
// reset as chip.Board left it.
func New(hw Hardware) (*Port, error) {
	blocks, err := regs.Open(hw.Space)
	if err != nil {
		return nil, err
	}
	clockMaxHz, err := readClockMax(&blocks.Rfic)
	if err != nil {
		return nil, err
	}
	rfic := &blocks.Rfic
	p := &Port{chip: chip.New(hw.Bus), blocks: blocks, clockMaxHz: clockMaxHz,
		linux: hw.Linux, sdr: hw.SDR,
		words: NewCount(rfic.Words), errors: NewCount(rfic.Errors),
		frameErrors: NewCount(rfic.FrameErrors), turnSlips: NewCount(rfic.TurnSlips), cleared: true}
	if err := p.hold(); err != nil {
		p.chip.Close()
		return nil, err
	}
	return p, nil
}

// Chip returns the chip's driver; Initialized says whether init ran.
func (p *Port) Chip() *chip.Chip {
	return p.chip
}

// Blocks returns the register blocks, as regs.Open returned them.
func (p *Port) Blocks() *regs.Blocks {
	return p.blocks
}

// Link returns the on-board link's two ends for a slot bound to Linux
// on port: Linux's, where a socket of the server binds, and the slots',
// which it sends to; each end's own port where the Hardware names one.
func (p *Port) Link(port uint16) (linux, sdr netip.AddrPort) {
	end := func(a netip.AddrPort) netip.AddrPort {
		if a.Port() != 0 {
			return a
		}
		return netip.AddrPortFrom(a.Addr(), port)
	}
	return end(p.linux), end(p.sdr)
}

// MarkChanged notes a change of what the chip receives or sends, from
// which a wait for the chains to settle counts.
func (p *Port) MarkChanged() {
	p.changed = time.Now()
}

// Changed returns the last change MarkChanged noted.
func (p *Port) Changed() time.Time {
	return p.changed
}

// Mode returns init's mode and, in 1R1T, its channels;
// MODE_UNSPECIFIED while the driver is not set up.
func (p *Port) Mode() (mode api.Mode, rx, tx uint32) {
	return p.mode, p.rx, p.tx
}

// Channels returns the channels each way of the mode init set: 2 in
// 2R2T, 1 in 1R1T, 0 without init.
func (p *Port) Channels() int {
	switch p.mode {
	case api.Mode_MODE_2R2T:
		return chip.ChannelCount
	case api.Mode_MODE_1R1T:
		return 1
	}
	return 0
}

// Watch adds f to the watchers: it runs at every Notify, on Notify's
// caller, before the reply of the request that made the change. Called at
// the start, by Register's of the packages above.
func (p *Port) Watch(f func(Change)) {
	p.watchers = append(p.watchers, f)
}

// Notify runs the watchers with c, on the calling goroutine: the worker's,
// or the start's before the worker runs.
func (p *Port) Notify(c Change) {
	for _, f := range p.watchers {
		f(c)
	}
}
