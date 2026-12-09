//
// chip.go: the AD9361 behind a Bus, and no-OS's driver for it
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
// A Chip holds the driver's state after Init, and a descriptor of its own
// for the chip's registers without it. The driver's state lives in this
// process only: a hold or a reset drops it, as the chip loses its settings
// then. PowerDown is ARCH-115's steps through the driver, which the port
// runs before its hold. Nothing here touches the gateware: the port's
// enable register and its hold are the data port's (internal/radio/port).
//

package chip

// #cgo CFLAGS: -DAXI_ADC_NOT_PRESENT -I${SRCDIR}
// #include <stdlib.h>
// #include "ad9361.h"
// #include "ad9361_api.h"
// #include "shim.h"
import "C"

import (
	"errors"
	"fmt"
	"runtime/cgo"
	"syscall"
	"time"
	"unsafe"
)

// The chip's registers, addresses 0x000 to 0x3ff; the product ID of an
// AD9361 in register 0x037's bits 7 to 3; the time RESETB is low in a
// reset's pulse, and the time the chip settles after it (ARCH-095).
const (
	RegisterCount = 1024
	ProductAD9361 = 0x08
	resetPulse    = time.Millisecond
)

// TemperatureInterval is the time between the chip's own measurements of
// its temperature, as Init sets it (temp_sense_measurement_interval_ms).
// TemperatureWait is the time after Init from which the first of them is
// surely in the register: the chip has no bit that says a measurement is
// done (ad9361.h's REG_TEMP_SENSE2 and REG_TEMPERATURE), and its register
// holds the interval in steps of 2^29 BBPLL clocks, rounded, which makes
// it up to a third longer at the BBPLL's lowest frequency; half an
// interval covers that and a margin.
const (
	TemperatureInterval = time.Second
	TemperatureWait     = TemperatureInterval * 3 / 2
)

// ErrNotInitialized is a call of the driver before Init, or after a hold
// or a reset dropped its state.
var ErrNotInitialized = errors.New("the AD9361's driver is not initialised")

// ErrNotAD9361 is a product ID that is not an AD9361's: a chip held in
// reset reads 0.
var ErrNotAD9361 = errors.New("no AD9361 answers")

// Chip is the AD9361 behind a Bus, with no-OS's driver once Init has run.
type Chip struct {
	bus    Bus
	handle cgo.Handle               // the Bus, as the shim's callbacks find it
	extra  *C.uintptr_t             // handle in C's memory: the shim descriptors' extra
	phy    *C.struct_ad9361_rf_phy  // the driver; nil before Init, after a hold or a reset
	raw    *C.struct_no_os_spi_desc // register access without the driver; nil until used
	txLock time.Duration            // the last power-up's time to the transmit lock (TxLock)
	// measured is when the temperature's register holds a measurement of
	// this initialisation at the latest: TemperatureWait after Init.
	measured time.Time
}

// New returns the chip behind bus, its driver not initialised. Close
// releases it.
func New(bus Bus) *Chip {
	c := &Chip{bus: bus, handle: cgo.NewHandle(bus)}
	c.extra = (*C.uintptr_t)(C.malloc(C.size_t(unsafe.Sizeof(C.uintptr_t(0)))))
	*c.extra = C.uintptr_t(c.handle)
	return c
}

// Close releases the driver, the own descriptor and the Bus's handle; the
// chip and its lines are left as they are. The Chip is not used after it;
// a second Close does nothing.
func (c *Chip) Close() {
	if c.extra == nil {
		return
	}
	c.drop()
	if c.raw != nil {
		C.no_os_spi_remove(c.raw)
		c.raw = nil
	}
	C.free(unsafe.Pointer(c.extra))
	c.extra = nil
	c.handle.Delete()
}

// Hold holds the chip in reset, RESETB low, and drops the driver's state:
// the chip loses its settings (ARCH-108).
func (c *Chip) Hold() error {
	c.drop()
	return c.bus.SetLine(ResetN, false)
}

// Reset pulses RESETB: low for a millisecond, then high and a millisecond
// to settle, so that the chip is in its power-up state and is programmed
// no sooner than its manual allows (ARCH-095). The driver's state is
// dropped.
func (c *Chip) Reset() error {
	// The driver's state goes with the chip's.
	c.drop()

	// The pulse.
	if err := c.bus.SetLine(ResetN, false); err != nil {
		return err
	}
	time.Sleep(resetPulse)
	if err := c.bus.SetLine(ResetN, true); err != nil {
		return err
	}
	time.Sleep(resetPulse)
	return nil
}

// Init runs no-OS's initialisation with the board's parameters, the data port
// LVDS (ARCH-132), at the sample rate InitRateHz: the chip's reset by RESETB,
// its clocks, synthesizers and calibrations, in 2R2T (rx and tx 0) or in 1R1T
// on receive channel rx and transmit channel tx (1 or 2 each). A driver of
// before is dropped first.
//
// Returns nil, an error for channels out of range, or the driver's error
// (its messages on standard error); the driver is not initialised then,
// and the chip, which the driver took out of reset, is held in reset
// again (ARCH-108), the hold's error joined to the driver's.
func (c *Chip) Init(rx, tx int) error {
	// The mode: both 0, or both a channel.
	two := rx == 0 && tx == 0
	if !two && (rx < 1 || rx > 2 || tx < 1 || tx > 2) {
		return fmt.Errorf("1R1T on channels %d and %d: %w", rx, tx, syscall.EINVAL)
	}

	// The parameters, 1R1T's set where asked.
	c.drop()
	p := c.parameters()
	if !two {
		p.two_rx_two_tx_mode_enable = 0
		p.one_rx_one_tx_mode_use_rx_num = C.uint8_t(rx)
		p.one_rx_one_tx_mode_use_tx_num = C.uint8_t(tx)
	}

	// The driver's initialisation.
	var phy *C.struct_ad9361_rf_phy
	if err := check("ad9361_init", C.ad9361_init(&phy, &p)); err != nil {
		return errors.Join(err, c.bus.SetLine(ResetN, false))
	}
	c.phy = phy
	c.measured = time.Now().Add(TemperatureWait)
	return nil
}

// PowerDown runs ARCH-115's steps through the driver on an initialised
// chip, while it is clocked: the state machine to ALERT, both
// synthesizers powered down, the auxiliary ADC powered down, the
// temperature's periodic measurement off. Every step is taken; returns
// the failures, joined, or ErrNotInitialized without the driver.
func (c *Chip) PowerDown() error {
	phy, err := c.driver()
	if err != nil {
		return err
	}
	return errors.Join(
		check("ad9361_set_en_state_machine_mode", C.ad9361_set_en_state_machine_mode(phy, C.ENSM_MODE_ALERT)),
		c.WriteRegister(C.REG_RX_SYNTH_POWER_DOWN_OVERRIDE, synthDown),
		c.WriteRegister(C.REG_TX_SYNTH_POWER_DOWN_OVERRIDE, synthDown),
		c.setBits(C.REG_AUXADC_CONFIG, C.AUXADC_POWER_DOWN, true),
		c.setBits(C.REG_TEMP_SENSE2, C.TEMP_SENSE_PERIODIC_ENABLE, false))
}

// Initialized says whether Init has run since the last hold or reset.
func (c *Chip) Initialized() bool {
	return c.phy != nil
}

// ReadRegister reads the chip's register at address.
func (c *Chip) ReadRegister(address uint16) (uint8, error) {
	// The SPI descriptor: the driver's, else the own.
	spi, err := c.spi(address)
	if err != nil {
		return 0, err
	}

	// The read: the value, or a negative errno.
	ret := C.ad9361_spi_read(spi, C.uint32_t(address))
	if err := check("ad9361_spi_read", ret); err != nil {
		return 0, err
	}
	return uint8(ret), nil
}

// WriteRegister writes value into the chip's register at address.
func (c *Chip) WriteRegister(address uint16, value uint8) error {
	spi, err := c.spi(address)
	if err != nil {
		return err
	}
	return check("ad9361_spi_write", C.ad9361_spi_write(spi, C.uint32_t(address), C.uint32_t(value)))
}

// Identify reads the product ID and the revision (register 0x037). Returns
// ErrNotAD9361, with the values, for a product ID not ProductAD9361.
func (c *Chip) Identify() (product, revision uint8, err error) {
	id, err := c.ReadRegister(C.REG_PRODUCT_ID)
	if err != nil {
		return 0, 0, err
	}
	product, revision = id&C.PRODUCT_ID_MASK, id&C.REV_MASK
	if product != ProductAD9361 {
		return product, revision, fmt.Errorf("product ID 0x%02x: %w", product, ErrNotAD9361)
	}
	return product, revision, nil
}

// spi returns the descriptor for register access at address: the
// driver's after Init, else the Chip's own, made on its first use.
func (c *Chip) spi(address uint16) (*C.struct_no_os_spi_desc, error) {
	// The address within the chip's registers.
	if address >= RegisterCount {
		return nil, fmt.Errorf("register 0x%x: %w", address, syscall.EINVAL)
	}

	// The driver's, then the own.
	if c.phy != nil {
		return c.phy.spi, nil
	}
	if c.raw == nil {
		p := c.parameters()
		var raw *C.struct_no_os_spi_desc
		if err := check("no_os_spi_init", C.no_os_spi_init(&raw, &p.spi_param)); err != nil {
			return nil, err
		}
		c.raw = raw
	}
	return c.raw, nil
}

// drop releases the driver's state, if there is one.
func (c *Chip) drop() {
	if c.phy != nil {
		C.ad9361_remove(c.phy)
		c.phy = nil
	}
}

// check returns the error of a no-OS call named name that returned ret: nil
// for 0 or more, else its negative errno wrapped with the name.
func check(name string, ret C.int32_t) error {
	if ret >= 0 {
		return nil
	}
	return fmt.Errorf("%s: %w", name, syscall.Errno(-ret))
}
