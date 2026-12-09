//
// life.go: the chip's life: reset, init, the power-up and the power-down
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

// A lease powers the radio up as init in 2R2T and a tuning (ARCH-115), and
// its end powers it fully down: what the holder started ends, both
// directions off, the chip's steps through the driver, then both holds,
// rfic_enable's reset bit and RESETB (ARCH-108, ARCH-115). A mode that a
// holder chose with init does not reach the next holder (REQ-RAD-007).

package port

import (
	"context"
	"fmt"
	"log/slog"
	"syscall"
	"time"

	"zesdr-server/api"
	"zesdr-server/internal/radio/chip"
	"zesdr-server/internal/regs"
)

const (
	// secondChannel is RX2's and TX2's number.
	secondChannel = 2
	// txAmpOff is rfic_tx_amp's value with the transmit amplifier's bias
	// off.
	txAmpOff = 0
	// portResetTime is how long Init holds the port's domain in reset
	// alone (ARCH-024).
	portResetTime = 100 * time.Microsecond
)

// PowerUp is control.Radio's power-up, on the worker: init in 2R2T, then
// the data port tuned, then rfic_turn_slips counted from this power-up,
// its tuning's slips left out. Returns the first error; control powers the
// radio down again then.
func (p *Port) PowerUp(ctx context.Context) error {
	if err := p.Init(ctx, api.Mode_MODE_2R2T, 0, 0); err != nil {
		return err
	}
	if _, err := p.Tune(ctx, 0); err != nil {
		return err
	}
	p.turnSlips.Clear()
	return nil
}

// PowerDown is control.Radio's power-down, on the worker (ARCH-115): the
// radio's users end what the holder started (ChangeLeaseEnd), both
// directions go off, an initialised chip takes the driver's power-down
// steps, and the port and the chip are held in reset. A step that fails is
// logged and the next follows; the hold is never skipped.
func (p *Port) PowerDown() {
	// What sends packets stops, then what the holder bound ends, the
	// port's own (a test, its transmit source, the amplifier) among it,
	// then both directions off: no packet is cut under way.
	p.Notify(ChangeLeaseEnding)
	p.Notify(ChangeLeaseEnd)
	p.StopTest()
	p.blocks.Rfic.TxSource.Write(regs.RficTxZeros)
	p.blocks.Rfic.TxAmp.Write(txAmpOff)
	if err := p.write(context.Background(), 0); err != nil {
		slog.Error("the directions not switched off", "error", err)
	}

	// The chip's steps, while it is clocked.
	if p.chip.Initialized() {
		if err := p.chip.PowerDown(); err != nil {
			slog.Error("the chip's power-down", "error", err)
		}
	}

	// The holds.
	p.forget()
	if err := p.hold(); err != nil {
		slog.Error("the chip is not held in reset", "error", err)
	}
}

// Reset pulses RESETB with both directions off and a hold released, and
// drops the driver's state until Init (ChangeChipReset first). Returns
// ctx's error (nothing done) or the reset line's.
func (p *Port) Reset(ctx context.Context) error {
	p.Notify(ChangeChipReset)
	if err := p.write(ctx, 0); err != nil {
		return err
	}
	p.forget()
	return p.chip.Reset()
}

// Init sets the chip up in full with the board's settings in mode: in
// MODE_1R1T on receive channel rx and transmit channel tx, 1 or 2 each; in
// MODE_2R2T both 0. The chip is reset first, the port's kind committed with
// both directions off (ARCH-079), and the transmit synthesizer left powered
// down (REQ-RAD-005). Once the chip's clock is set, the port's domain is held
// in reset alone and released (ARCH-024). Returns nil, an error wrapping
// EINVAL for a mode or channels out of range, CheckRate's for init's own rate,
// chip.InitRateHz, beyond a limit in mode (nothing done either way), ctx's, or
// the chip's.
func (p *Port) Init(ctx context.Context, mode api.Mode, rx, tx uint32) error {
	// The mode and its channels.
	one := mode == api.Mode_MODE_1R1T
	switch {
	case mode == api.Mode_MODE_2R2T && rx == 0 && tx == 0:
	case one && rx >= 1 && rx <= chip.ChannelCount && tx >= 1 && tx <= chip.ChannelCount:
	default:
		return fmt.Errorf("mode %v on channels %d and %d: %w", mode, rx, tx, syscall.EINVAL)
	}

	// Init's rate, within the chip's limits and the build's in the mode.
	if err := p.CheckRate(chip.InitRateHz, mode); err != nil {
		return err
	}

	// The reset, then the kind with both directions off.
	if err := p.Reset(ctx); err != nil {
		return err
	}
	p.blocks.Rfic.OneChannel.Write(oneChannelWord(one, rx, tx))
	if err := p.write(ctx, 0); err != nil {
		return err
	}

	// The driver, then transmit's synthesizer down.
	if err := p.chip.Init(int(rx), int(tx)); err != nil {
		return err
	}
	p.mode, p.rx, p.tx = mode, rx, tx
	p.MarkChanged()

	// The port's domain, its serialisers among them, reset again on the
	// chip's clock as set, the chip left running (ARCH-024).
	p.pulsePort()
	return p.chip.PowerTxSynth(chip.SynthDown)
}

// oneChannelWord returns rfic_one_channel for the mode: 0 in 2R2T; in
// 1R1T on, with receive on RX2 and transmit on TX2 where their channels
// are 2 (ARCH-079: RX1 with TX2 is a one-channel port all the same).
func oneChannelWord(one bool, rx, tx uint32) uint32 {
	if !one {
		return 0
	}
	word := uint32(1) << regs.RficOneChannelOnShift
	if rx == secondChannel {
		word |= 1 << regs.RficOneChannelRx2Shift
	}
	if tx == secondChannel {
		word |= 1 << regs.RficOneChannelTx2Shift
	}
	return word
}

// hold holds the chip in reset through rfic_enable's reset bit, under the
// enable lock, then through RESETB, which drops the driver's state.
func (p *Port) hold() error {
	p.enable.Lock()
	p.blocks.Rfic.Enable.Write(uint32(holdWord))
	p.enable.Unlock()
	return p.chip.Hold()
}

// forget drops init's mode: the driver's state is going.
func (p *Port) forget() {
	p.mode, p.rx, p.tx = api.Mode_MODE_UNSPECIFIED, 0, 0
}

// joinDown returns err with the synthesizer's power-down failure, down,
// beside it where there is one.
func joinDown(err, down error) error {
	if down == nil {
		return err
	}
	if err == nil {
		return down
	}
	return fmt.Errorf("%w; the transmit synthesizer not powered down: %v", err, down)
}
