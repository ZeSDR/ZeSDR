//
// synth.go: the transmit synthesizer's power and lock, the chip's flags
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

// With transmit off the transmit synthesizer is powered down through
// register 0x051's overrides, so that it neither radiates nor draws
// (REQ-RAD-005); it is powered, and its lock waited for, before transmit
// goes on, and for the settings whose calibrations need it. The state
// flags are the registers `status` reads.

package chip

// #include "ad9361.h"
// #include "ad9361_api.h"
import "C"

import (
	"errors"
	"fmt"
	"syscall"
	"time"
)

const (
	// synthDown is a synthesizer's power-down overrides, the five bits of
	// registers 0x050 and 0x051 alike: the whole synthesizer (ARCH-115).
	synthDown = C.TX_LO_POWER_DOWN | C.TX_SYNTH_VCO_ALC_POWER_DOWN | C.TX_SYNTH_PTAT_POWER_DOWN |
		C.TX_SYNTH_VCO_POWER_DOWN | C.TX_SYNTH_VCO_LDO_POWER_DOWN
	// txLockTimeout is how long a lock is waited for.
	txLockTimeout = 10 * time.Millisecond
	// txLockPoll is how often the lock is looked at.
	txLockPoll = 10 * time.Microsecond
	// ensmMask is register 0x017's state field.
	ensmMask = 0xF
)

// SynthMode is what PowerTxSynth makes of the transmit synthesizer.
type SynthMode int

// The three modes.
const (
	// SynthDown powers it down.
	SynthDown SynthMode = iota
	// SynthPowered powers it and waits for it to settle at the LO it
	// stands at, without asking for its lock: before a new transmit LO,
	// whose own lock is then waited for (TxLock). The VCO calibration a
	// retune runs on a synthesizer just powered calibrates it wrong, and it
	// locks off its LO.
	SynthPowered
	// SynthLocked powers it and waits for its lock, calibrating the VCO
	// again once if it does not come; without the lock it is powered down
	// again, so that the next switch-on starts the same way.
	SynthLocked
)

// ErrNoLock is the transmit synthesizer's lock that did not come.
var ErrNoLock = fmt.Errorf("the transmit synthesizer does not lock: %w", syscall.ENOLCK)

// State is the chip's state as register reads give it.
type State struct {
	Ensm        uint8 // the state machine's state, register 0x017 bits 3-0
	BBPLLLocked bool
	RxLOLocked  bool
	TxLOLocked  bool
	TxSynthOn   bool // the transmit synthesizer powered
}

// PowerTxSynth makes the transmit synthesizer what mode says. Without the
// driver it does nothing: there is nothing to power. Returns nil, the
// error of a register access, or ErrNoLock for SynthLocked.
func (c *Chip) PowerTxSynth(mode SynthMode) error {
	if c.phy == nil {
		return nil
	}
	pd, err := c.ReadRegister(C.REG_TX_SYNTH_POWER_DOWN_OVERRIDE)
	if err != nil {
		return err
	}

	// Down; or powered where it is down.
	if mode == SynthDown {
		return c.WriteRegister(C.REG_TX_SYNTH_POWER_DOWN_OVERRIDE, pd|synthDown)
	}
	if pd&synthDown == 0 {
		return nil
	}
	if err := c.WriteRegister(C.REG_TX_SYNTH_POWER_DOWN_OVERRIDE, pd&^synthDown); err != nil {
		return err
	}

	// Settled, or locked; without its lock down again.
	if mode == SynthPowered {
		_, err := c.waitTxLock(time.Now())
		return err
	}
	if err := c.TxLock(); err != nil {
		return errors.Join(err, c.WriteRegister(C.REG_TX_SYNTH_POWER_DOWN_OVERRIDE, pd|synthDown))
	}
	return nil
}

// TxLock waits for the transmit synthesizer's lock; if it does not come,
// it writes the transmit LO again, which calibrates the VCO, and looks once
// more. The time to the lock is kept for TxLockTime. Returns nil,
// ErrNotInitialized, a driver's or a register's error, or ErrNoLock.
func (c *Chip) TxLock() error {
	phy, err := c.driver()
	if err != nil {
		return err
	}
	start := time.Now()
	locked, err := c.waitTxLock(start)
	if err == nil && !locked {
		var hz C.uint64_t
		err = check("ad9361_get_tx_lo_freq", C.ad9361_get_tx_lo_freq(phy, &hz))
		if err == nil {
			err = check("ad9361_set_tx_lo_freq", C.ad9361_set_tx_lo_freq(phy, hz))
		}
		if err == nil {
			locked, err = c.flag(C.REG_TX_CP_OVERRANGE_VCO_LOCK, C.VCO_LOCK)
		}
	}
	c.txLock = time.Since(start)
	if err != nil {
		return err
	}
	if !locked {
		return ErrNoLock
	}
	return nil
}

// TxLockTime is the last power-up's time to the transmit synthesizer's
// lock (TxLock).
func (c *Chip) TxLockTime() time.Duration {
	return c.txLock
}

// State reads the chip's state flags (registers 0x017, 0x05E, 0x247,
// 0x287 and 0x051). Returns the state, or the first access's error.
func (c *Chip) State() (State, error) {
	var s State
	state, err := c.ReadRegister(C.REG_STATE)
	if err != nil {
		return s, err
	}
	s.Ensm = state & ensmMask
	flags := []struct {
		to       *bool
		address  uint16
		mask     uint8
		inverted bool
	}{
		{&s.BBPLLLocked, C.REG_CH_1_OVERFLOW, C.BBPLL_LOCK, false},
		{&s.RxLOLocked, C.REG_RX_CP_OVERRANGE_VCO_LOCK, C.VCO_LOCK, false},
		{&s.TxLOLocked, C.REG_TX_CP_OVERRANGE_VCO_LOCK, C.VCO_LOCK, false},
		{&s.TxSynthOn, C.REG_TX_SYNTH_POWER_DOWN_OVERRIDE, synthDown, true},
	}
	for _, f := range flags {
		on, err := c.flag(f.address, f.mask)
		if err != nil {
			return s, err
		}
		*f.to = on != f.inverted
	}
	return s, nil
}

// waitTxLock looks at the transmit lock from start on, txLockTimeout at
// most. Returns whether it came, or a register's error.
func (c *Chip) waitTxLock(start time.Time) (bool, error) {
	for {
		locked, err := c.flag(C.REG_TX_CP_OVERRANGE_VCO_LOCK, C.VCO_LOCK)
		if err != nil || locked || time.Since(start) >= txLockTimeout {
			return locked, err
		}
		time.Sleep(txLockPoll)
	}
}

// flag says whether any bit of mask is set in the register at address.
func (c *Chip) flag(address uint16, mask uint8) (bool, error) {
	value, err := c.ReadRegister(address)
	return value&mask != 0, err
}
