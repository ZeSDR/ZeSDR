//
// tune.go: the data port's delays tuned to the centre of their eye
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

// Each sweep runs at three sample rates, no-OS's own tuning's (25, 40 and
// 61.44 MS/s), each within the build's limit, and a point fails where a test
// of the port at any rate has an error or does not finish; the widest passing
// run's centre is kept, as no-OS's ad9361_dig_tune_delay keeps it. The chip's
// delays of a direction are swept in two passes of 16 points: the data's
// delay with the clock's at 0, then the clock's at its largest and the data's
// falling. Receive, on the chip's PRBS, is tuned in three sweeps (ARCH-086):
// the gateware's receive tap over its 32 taps with the chip's receive delays
// at 0, the chip's delays at that tap, and the taps again at the delays
// chosen. Transmit is tuned through the chip's loopback on the gateware's
// PRBS. The chip's delays are written into the driver's table, which a later
// init of the lease writes. What the sweeps change is put back: the clock
// chains, the directions, the transmit source, the chip's test registers,
// its state machine, and on a failure the chip's delays; the tap is not, as
// every sweep starts at tap 0, and a failure leaves it at 0 (ARCH-086).

package port

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"syscall"

	"zesdr-server/api"
	"zesdr-server/internal/radio/chip"
	"zesdr-server/internal/regs"
)

const (
	// TuneWords is a point's test of the port by default: 1.6 ms at
	// 61.44 MHz.
	TuneWords = 100000
	// tunePasses is the sweeps per rate: the data's delay, then the
	// clock's.
	tunePasses = 2
	// tunePoints is a pass's points, a delay each.
	tunePoints = chip.DelayMax + 1
	// mapPass and mapFail draw a point of a sweep's map.
	mapPass, mapFail = 'o', '#'
)

// tuneRates are the sample rates the window must hold at, as no-OS's
// ad9361_dig_tune_delay sets them.
var tuneRates = []uint32{25_000_000, 40_000_000, 61_440_000}

// errNoEye is a direction without a passing delay.
var errNoEye = fmt.Errorf("no delay passes the data port's test: %w", syscall.EIO)

// sweep is one direction's failed points, per pass and point.
type sweep [tunePasses][tunePoints]bool

// tapSweep is the receive tap's failed taps.
type tapSweep [regs.RficIdelayTaps]bool

// kept is what a tuning changes and puts back.
type kept struct {
	clocks           chip.ClockChain
	rxDelay, txDelay uint8
	ensm             uint8
}

// Tune tunes the data port: receive by the gateware's receive tap, the
// chip's delays at it and the tap again, transmit by the chip's delays,
// words words per point (0: TuneWords). Needs init. Returns the reply, and
// an error: ErrNotInitialized, CheckRate's for a rate of the sweeps beyond
// a limit (nothing changed), ctx's, a direction without a passing delay
// (the reply says which), or the chip's; the chip's delays are put back
// then, and the tap and the reply's tap are 0.
func (p *Port) Tune(ctx context.Context, words uint32) (*api.TuneReply, error) {
	// The driver, the words.
	if !p.chip.Initialized() {
		return nil, chip.ErrNotInitialized
	}
	if words == 0 {
		words = TuneWords
	}

	// Every rate of the sweeps within the limits, before anything is
	// changed.
	for _, rate := range tuneRates {
		if err := p.CheckRate(rate, p.mode); err != nil {
			return nil, err
		}
	}

	// What the sweeps change, kept; transmit muted before the test
	// switches it on.
	k, err := p.keep()
	if err != nil {
		return nil, err
	}
	reply := &api.TuneReply{Words: uint64(words), Rx: &api.TuneDirection{}, Tx: &api.TuneDirection{}}
	if err := p.chip.MuteTX(true); err != nil {
		return nil, err
	}

	// Receive on the chip's pattern, then transmit through its loopback.
	t, err := p.beginTest(ctx, chip.PatternRx)
	if err != nil {
		return nil, errors.Join(err, p.chip.MuteTX(false))
	}
	err = p.tuneReceive(ctx, words, reply.Rx)
	if err == nil {
		err = p.pattern(chip.PatternLoopback)
	}
	if err == nil {
		err = p.tuneDirection(ctx, chip.TX, words, reply.Tx)
	}

	// As found, the delays tuned or as found.
	return reply, errors.Join(err, p.endTest(ctx, t, false), p.restore(k, err == nil, reply))
}

// keep reads what a tuning changes.
func (p *Port) keep() (kept, error) {
	k := kept{}
	var err error
	k.clocks, err = p.chip.ClockChain()
	if err == nil {
		k.rxDelay, k.txDelay, err = p.chip.Delays()
	}
	if err == nil {
		k.ensm, err = p.chip.EnsmState()
	}
	return k, err
}

// restore puts back what a tuning changed beside its test (endTest's):
// the clock chains in force before it, its state machine and its mute;
// the tuned delays into the driver's table, or, when tuned is false, the
// delays as found and the tap at 0, in the gateware and in the reply.
// Returns the joined failures.
func (p *Port) restore(k kept, tuned bool, reply *api.TuneReply) error {
	// The chains.
	err := p.chip.SetClockChain(k.clocks)

	// The delays.
	if tuned {
		err = errors.Join(err, p.chip.SetInterfaceDelays(
			chip.DelayWord(uint8(reply.Rx.ClockDelay), uint8(reply.Rx.DataDelay)),
			chip.DelayWord(uint8(reply.Tx.ClockDelay), uint8(reply.Tx.DataDelay))))
	} else {
		err = errors.Join(err, p.chip.SetDelays(k.rxDelay, k.txDelay))
		p.blocks.Rfic.RxDelay.Write(0)
		reply.Rx.Tap = 0
	}

	// The state machine and the mute.
	return errors.Join(err, p.chip.RestoreEnsm(k.ensm), p.chip.MuteTX(false))
}

// tuneReceive tunes receive in three sweeps (ARCH-086), filling out: the
// receive tap with the chip's receive delays at 0, the chip's delays at
// the tap kept, and the tap again at the delays kept. Returns ctx's error,
// the chip's, or errNoEye, out's Ok false then.
func (p *Port) tuneReceive(ctx context.Context, words uint32, out *api.TuneDirection) error {
	// The tap, the chip's delays at 0.
	err := p.chip.SetDelay(chip.RX, 0, 0, true)
	if err == nil {
		err = p.tuneTap(ctx, words, out)
	}

	// The chip's delays at that tap, then the tap in the eye as it stands.
	if err == nil {
		err = p.tuneDirection(ctx, chip.RX, words, out)
	}
	if err == nil {
		err = p.tuneTap(ctx, words, out)
	}
	out.Ok = out.Ok && err == nil
	return err
}

// tuneTap sweeps the receive tap at every rate, adds the sweep's map to
// out's and keeps the widest passing run's centre, in the gateware and in
// out. Returns ctx's error, the chip's, or errNoEye.
func (p *Port) tuneTap(ctx context.Context, words uint32, out *api.TuneDirection) error {
	// Each rate, each tap: an error or no end fails the tap.
	var s tapSweep
	rfic := &p.blocks.Rfic
	for _, rate := range tuneRates {
		if err := p.chip.SetClockChainRate(rate); err != nil {
			return err
		}
		portHz := uint32(portClock(rate, p.mode))
		for tap := range uint32(len(s)) {
			if err := ctx.Err(); err != nil {
				return err
			}
			rfic.RxDelay.Write(tap)
			r, err := p.runTest(ctx, words, portHz)
			if err != nil {
				return err
			}
			s[tap] = s[tap] || !r.Done || r.Errors != 0
		}
	}

	// The map, and the widest run's centre.
	out.TapMaps = append(out.TapMaps, drawMap(s[:]))
	start, n := chip.Widest(s[:])
	if n == 0 {
		return errNoEye
	}
	out.Tap = start + n/2
	rfic.RxDelay.Write(out.Tap)
	return nil
}

// tuneDirection sweeps direction d and keeps the widest passing run's
// centre, filling out. Returns ctx's error, the chip's, or errNoEye.
func (p *Port) tuneDirection(ctx context.Context, d chip.Direction, words uint32, out *api.TuneDirection) error {
	// The sweep, and its maps.
	s, err := p.sweep(ctx, d, words)
	if err != nil {
		return err
	}
	out.Tuned = true
	for pass := range s {
		out.Maps = append(out.Maps, drawMap(s[pass][:]))
	}

	// The widest run of either pass: (0, data) from pass 0, (clock, 0)
	// from pass 1.
	s0, n0 := chip.Widest(s[0][:])
	s1, n1 := chip.Widest(s[1][:])
	if n0 == 0 && n1 == 0 {
		return errNoEye
	}
	out.Ok = true
	if n1 > n0 {
		out.ClockDelay = s1 + n1/2
	} else {
		out.DataDelay = s0 + n0/2
	}
	return p.chip.SetDelay(d, uint8(out.ClockDelay), uint8(out.DataDelay), true)
}

// sweep tests direction d at every rate and point of both passes.
// Returns the failed points, or ctx's error or the chip's.
func (p *Port) sweep(ctx context.Context, d chip.Direction, words uint32) (sweep, error) {
	var s sweep
	for _, rate := range tuneRates {
		// The rate, and the port's clock a test is timed on.
		if err := p.chip.SetClockChainRate(rate); err != nil {
			return s, err
		}
		portHz := uint32(portClock(rate, p.mode))
		for pass := range tunePasses {
			for point := range tunePoints {
				// The point's delays: the data's rising, or the clock's at
				// its largest and the data's falling.
				clock, data := uint8(0), uint8(point)
				if pass == 1 {
					clock, data = chip.DelayMax, uint8(chip.DelayMax-point)
				}
				if err := ctx.Err(); err != nil {
					return s, err
				}
				if err := p.chip.SetDelay(d, clock, data, point == 0); err != nil {
					return s, err
				}

				// The test: an error or no end fails the point.
				r, err := p.runTest(ctx, words, portHz)
				if err != nil {
					return s, err
				}
				s[pass][point] = s[pass][point] || !r.Done || r.Errors != 0
			}
		}
	}
	return s, nil
}

// drawMap draws a pass's points: mapPass for a point that passed, mapFail
// for one that failed.
func drawMap(failed []bool) string {
	var b strings.Builder
	for _, f := range failed {
		if f {
			b.WriteRune(mapFail)
		} else {
			b.WriteRune(mapPass)
		}
	}
	return b.String()
}
