//
// dataport.go: the chip's side of the data port and its test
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

// The data port's delays live in the chip (registers 0x006 and 0x007), its
// test pattern in its BIST and observe registers (0x3F4, 0x3F5): the port
// package tunes and tests the port through these, the gateware's side
// through the registers it owns.

package chip

// #include "ad9361.h"
// #include "ad9361_api.h"
import "C"

import "errors"

const (
	// delayMax is a delay register's largest field value, 4 bits each.
	delayMax = 0xF
	// delayClockShift is where the clock's delay sits in a delay register,
	// DATA_CLK_DELAY and FB_CLK_DELAY alike; the data's is bits 3-0.
	delayClockShift = 4
	// bistPointRx is BIST_CTRL_POINT(2), the BIST at the receive port; the
	// macro takes an argument, which cgo cannot call.
	bistPointRx = 2 << 2
)

// Pattern is what the chip's test sequence does (REQ-RAD-009).
type Pattern int

// The patterns.
const (
	// PatternOff: no test pattern, no loopback.
	PatternOff Pattern = iota
	// PatternRx: the chip sends its PRBS on the receive port.
	PatternRx
	// PatternLoopback: the chip loops the transmit port back onto the
	// receive port, which the gateware's PRBS passes through.
	PatternLoopback
	// PatternTx: the chip checks a PRBS on its transmit port.
	PatternTx
)

// TestModes is the chip's test registers as they stand, so that a test
// that changes them puts them back.
type TestModes struct {
	bist, observe uint8
}

// DelayMax is a delay's largest value, the last point of a sweep.
const DelayMax = delayMax

// Delays reads the data port's delay registers: receive's (0x006) and
// transmit's (0x007), each the clock's delay in bits 7-4 and the data's in
// bits 3-0.
func (c *Chip) Delays() (rx, tx uint8, err error) {
	rx, err = c.ReadRegister(C.REG_RX_CLOCK_DATA_DELAY)
	if err == nil {
		tx, err = c.ReadRegister(C.REG_TX_CLOCK_DATA_DELAY)
	}
	return rx, tx, err
}

// SetDelays writes both delay registers as Delays read them.
func (c *Chip) SetDelays(rx, tx uint8) error {
	return errors.Join(c.WriteRegister(C.REG_RX_CLOCK_DATA_DELAY, rx),
		c.WriteRegister(C.REG_TX_CLOCK_DATA_DELAY, tx))
}

// DelayWord is a delay register's value for clock and data, 0 to DelayMax
// each.
func DelayWord(clock, data uint8) uint8 {
	return (clock&delayMax)<<delayClockShift | data&delayMax
}

// SetDelay writes direction d's delay register with clock and data, as
// the driver's ad9361_set_intf_delay does: a change of the clock's delay
// (clockChanged) with the state machine held in ALERT, then FDD again.
func (c *Chip) SetDelay(d Direction, clock, data uint8, clockChanged bool) error {
	// The register of the direction.
	address := uint16(C.REG_RX_CLOCK_DATA_DELAY)
	if d == TX {
		address = C.REG_TX_CLOCK_DATA_DELAY
	}

	// The write, in ALERT where the clock's delay moves.
	if clockChanged {
		if err := c.ForceEnsm(EnsmAlert); err != nil {
			return err
		}
	}
	err := c.WriteRegister(address, DelayWord(clock, data))
	if clockChanged {
		err = errors.Join(err, c.ForceEnsm(EnsmFDD))
	}
	return err
}

// TestModes reads the chip's test registers, for SetTestModes to put back.
func (c *Chip) TestModes() (TestModes, error) {
	var m TestModes
	var err error
	m.bist, err = c.ReadRegister(C.REG_BIST_CONFIG)
	if err == nil {
		m.observe, err = c.ReadRegister(C.REG_OBSERVE_CONFIG)
	}
	return m, err
}

// SetTestModes writes the chip's test registers back as TestModes read
// them.
func (c *Chip) SetTestModes(m TestModes) error {
	return errors.Join(c.WriteRegister(C.REG_BIST_CONFIG, m.bist),
		c.WriteRegister(C.REG_OBSERVE_CONFIG, m.observe))
}

// SetPattern sets the chip's test sequence to p, as ad9361_bist_prbs and
// ad9361_bist_loopback write it: the BIST's control point and enable
// (0x3F4), the data port's loop test (0x3F5).
func (c *Chip) SetPattern(p Pattern) error {
	// The loop test's bits, the rest of 0x3F5 as it is.
	observe, err := c.ReadRegister(C.REG_OBSERVE_CONFIG)
	if err != nil {
		return err
	}
	observe &^= C.DATA_PORT_SP_HD_LOOP_TEST_OE | C.DATA_PORT_LOOP_TEST_ENABLE
	if p == PatternLoopback {
		observe |= C.DATA_PORT_LOOP_TEST_ENABLE
	}

	// The BIST's control point: the receive port, or 0, the transmit port.
	var bist uint8
	switch p {
	case PatternRx:
		bist = C.BIST_ENABLE | bistPointRx
	case PatternTx:
		bist = C.BIST_ENABLE
	}
	if err := c.WriteRegister(C.REG_BIST_CONFIG, bist); err != nil {
		return err
	}
	return c.WriteRegister(C.REG_OBSERVE_CONFIG, observe)
}

// setBits sets (on) or clears the bits of mask in the register at
// address, the rest as it is.
func (c *Chip) setBits(address uint16, mask uint8, on bool) error {
	value, err := c.ReadRegister(address)
	if err != nil {
		return err
	}
	if on {
		return c.WriteRegister(address, value|mask)
	}
	return c.WriteRegister(address, value&^mask)
}
