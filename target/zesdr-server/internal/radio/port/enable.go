//
// enable.go: rfic_enable's one writer, and transmit's synthesizer with it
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

// Every write of rfic_enable and rfic_apply goes through write, under the
// enable lock, which TransmitOff takes as well (ARCH-107): a holder's loss
// switches transmit off between two writes of a handler, never inside one,
// and a handler whose call was cancelled cannot switch it on again. The
// lock is held across no SPI transfer and no sleep: the transmit
// synthesizer is powered before transmit goes on and down after it went
// off, outside the lock (REQ-RAD-005).

package port

import (
	"context"
	"log/slog"
	"time"

	"zesdr-server/internal/radio/chip"
	"zesdr-server/internal/regs"
)

// Enable is rfic_enable's word: its directions, the chip's hold and the
// port's alone (ARCH-024).
type Enable uint32

// The bits of Enable.
const (
	EnableRx    Enable = 1 << regs.RficEnableRxShift
	EnableTx    Enable = 1 << regs.RficEnableTxShift
	EnableReset Enable = 1 << regs.RficEnableResetShift
	EnablePort  Enable = 1 << regs.RficEnablePortShift
	EnableBoth         = EnableRx | EnableTx
	// holdWord is rfic_enable with the chip held in reset, both directions
	// off.
	holdWord = EnableReset
)

const (
	// applyCommit is rfic_apply's bit: the kind and the directions
	// written are the set (ARCH-079).
	applyCommit = 1
	// chainsUp is the time the chains take to power up when switched on.
	chainsUp = time.Millisecond
)

// Enabled reads rfic_enable.
func (p *Port) Enabled() Enable {
	return Enable(p.blocks.Rfic.Enable.Read())
}

// SetEnable switches the directions to e, or holds the chip in reset for
// a word with EnableReset, whose driver's state then goes (ChangeChipReset).
// Receive switched off tells its users first (ChangeReceiveOff); transmit
// switched on powers its synthesizer and waits for its lock first, and
// switched off powers it down. Returns nil, the context's error when ctx
// is done (nothing written), the synthesizer's error (nothing written), or
// the reset line's.
func (p *Port) SetEnable(ctx context.Context, e Enable) error {
	was := p.Enabled()

	// The hold: the driver's state goes with the chip's.
	if e&EnableReset != 0 {
		p.Notify(ChangeChipReset)
		if err := p.write(ctx, holdWord); err != nil {
			return err
		}
		p.forget()
		return p.chip.Hold()
	}

	// Receive's users stop before it goes; transmit's synthesizer locked
	// before TXNRX rises.
	if was&EnableRx != 0 && e&EnableRx == 0 {
		p.Notify(ChangeReceiveOff)
	}
	txOn := e&EnableTx != 0 && was&EnableTx == 0
	if txOn {
		if err := p.chip.PowerTxSynth(chip.SynthLocked); err != nil {
			return err
		}
	}

	// The directions, then the synthesizer down where transmit went off
	// (or did not go on); a direction switched on is a change to settle.
	err := p.write(ctx, e)
	if err == nil && e&^was&EnableBoth != 0 {
		p.MarkChanged()
	}
	if (err != nil && txOn) || (err == nil && e&EnableTx == 0 && was&EnableTx != 0) {
		return joinDown(err, p.chip.PowerTxSynth(chip.SynthDown))
	}
	return err
}

// BothOn switches both directions on, and waits for the chains to power
// up where they were not both on. Returns SetEnable's error.
func (p *Port) BothOn(ctx context.Context) error {
	was := p.Enabled()
	if err := p.SetEnable(ctx, was&EnableBoth|EnableBoth); err != nil {
		return err
	}
	if was&EnableBoth != EnableBoth {
		time.Sleep(chainsUp)
	}
	return nil
}

// TransmitOff is control.Radio's transmit off, at once on the lease's
// goroutine, under the enable lock (ARCH-107): transmit off, receive as it
// is. It touches no SPI: TransmitLost follows on the worker.
func (p *Port) TransmitOff() {
	p.enable.Lock()
	defer p.enable.Unlock()
	word := Enable(p.blocks.Rfic.Enable.Read())
	if word&EnableTx == 0 {
		return
	}
	p.blocks.Rfic.Enable.Write(uint32(word &^ EnableTx))
	if word&EnableReset == 0 {
		p.blocks.Rfic.Apply.Write(applyCommit)
	}
}

// TransmitLost is control.Radio's follow-up of TransmitOff, on the worker
// once the lost holder's cancelled handler has returned: the radio's
// packages end what transmits (ChangeTransmitOff), and the transmit
// synthesizer goes down (REQ-RAD-005); a failure is logged.
func (p *Port) TransmitLost() {
	p.Notify(ChangeTransmitOff)
	if err := p.chip.PowerTxSynth(chip.SynthDown); err != nil {
		slog.Error("the transmit synthesizer not powered down after a loss", "error", err)
	}
}

// write writes e into rfic_enable under the enable lock, and commits it
// with rfic_apply unless it holds the port in reset, which commits as it
// is written (ARCH-079). Returns ctx's error, checked under the lock,
// without writing.
func (p *Port) write(ctx context.Context, e Enable) error {
	p.enable.Lock()
	defer p.enable.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	p.store(e)
	return nil
}

// store writes rfic_enable as e and, without the reset bit, commits the
// set with rfic_apply; the enable lock is held.
func (p *Port) store(e Enable) {
	p.blocks.Rfic.Enable.Write(uint32(e))
	if e&EnableReset == 0 {
		p.blocks.Rfic.Apply.Write(applyCommit)
	}
}

// pulsePort holds the port's domain alone for portResetTime, the chip
// running, and releases it with both directions off (ARCH-024). It takes
// no context, so that no cancellation leaves the domain held.
func (p *Port) pulsePort() {
	p.enable.Lock()
	p.store(EnablePort)
	p.enable.Unlock()
	time.Sleep(portResetTime)
	p.enable.Lock()
	p.store(0)
	p.enable.Unlock()
}
