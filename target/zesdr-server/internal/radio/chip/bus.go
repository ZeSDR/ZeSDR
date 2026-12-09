//
// bus.go: the chip's Bus and the board's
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
// The hardware's one boundary on the chip's side: the stand-in replaces the
// Bus and nothing else. The board's Bus is board.c's devices, opened under the
// radio's lock, which the caller has taken before (regs.Board, ARCH-094).
//

package chip

// #include <stdlib.h>
// #include "shim.h"
import "C"

import (
	"fmt"
	"syscall"
	"unsafe"
)

// Line is a control line of the AD9361 that a Bus drives.
type Line int

// The lines: RESETB alone, active low, which no-OS pulses at its
// initialisation and the Chip drives to hold the chip in reset.
const (
	ResetN Line = iota
)

// Bus is the AD9361's SPI port and its control lines, which no-OS's
// platform shim reaches through cgo.
type Bus interface {
	// Transfer is one full-duplex SPI transfer, the chip selected for its
	// length: tx sent, rx filled; both of one length.
	Transfer(tx, rx []byte) error
	// SetLine drives a control line high or low.
	SetLine(line Line, high bool) error
}

// The board's devices: the radio's links in /dev/zesdr (ARCH-111), the
// SPI clock at most, the reset line's name in the device tree (ARCH-113)
// and the name a requested line carries as its consumer.
const (
	boardSPIDevice = "/dev/zesdr/spi"
	boardGPIOChip  = "/dev/zesdr/gpio"
	boardSPIHz     = 10_000_000
	boardResetName = "rst_n"
	boardConsumer  = "zesdr-server"
)

// board is the board's Bus: the SPI device's and the reset line's
// descriptors, both held for the program's life.
type board struct {
	spi, reset C.int
}

// Board opens the board's SPI device and GPIO chip, and drives RESETB low.
// The line is found by its name, and is low before the SPI device is
// opened, so that a server that starts holds the chip in reset first
// (ARCH-108).
//
// Returns the Bus, or an error naming the device; on an error nothing is
// left open, and RESETB is low if its line was found.
func Board() (Bus, error) {
	// RESETB low, through its line found by name.
	chip, name, consumer := C.CString(boardGPIOChip), C.CString(boardResetName), C.CString(boardConsumer)
	defer C.free(unsafe.Pointer(chip))
	defer C.free(unsafe.Pointer(name))
	defer C.free(unsafe.Pointer(consumer))
	reset := C.shim_gpio_request_low(chip, name, consumer)
	if reset < 0 {
		return nil, fmt.Errorf("%s, line %s: %w", boardGPIOChip, boardResetName, syscall.Errno(-reset))
	}

	// The SPI device in the AD9361's mode; the line let go on a failure,
	// which keeps it low.
	path := C.CString(boardSPIDevice)
	defer C.free(unsafe.Pointer(path))
	spi := C.shim_spi_open(path, boardSPIHz)
	if spi < 0 {
		syscall.Close(int(reset))
		return nil, fmt.Errorf("%s: %w", boardSPIDevice, syscall.Errno(-spi))
	}
	return &board{spi: spi, reset: reset}, nil
}

// Transfer is one transfer on the SPI device (Bus).
func (b *board) Transfer(tx, rx []byte) error {
	// One length, not empty: the transfer's.
	if len(tx) == 0 || len(tx) != len(rx) {
		return fmt.Errorf("SPI transfer of %d bytes into %d: %w", len(tx), len(rx), syscall.EINVAL)
	}

	// The transfer, both buffers Go's for its time.
	ret := C.shim_spi_transfer(b.spi, (*C.uint8_t)(unsafe.Pointer(&tx[0])), (*C.uint8_t)(unsafe.Pointer(&rx[0])),
		C.uint32_t(len(tx)), boardSPIHz)
	if ret < 0 {
		return fmt.Errorf("%s: %w", boardSPIDevice, syscall.Errno(-ret))
	}
	return nil
}

// SetLine drives RESETB, the board's one line (Bus).
func (b *board) SetLine(line Line, high bool) error {
	// The line known.
	if line != ResetN {
		return fmt.Errorf("no control line %d: %w", line, syscall.EINVAL)
	}

	// Its level.
	level := C.int(0)
	if high {
		level = 1
	}
	if ret := C.shim_gpio_set(b.reset, level); ret < 0 {
		return fmt.Errorf("%s, line %s: %w", boardGPIOChip, boardResetName, syscall.Errno(-ret))
	}
	return nil
}
