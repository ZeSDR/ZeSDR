//
// callbacks.go: the Go side of the platform shim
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
// The two functions that shim.c calls for no-OS: a transfer and a line's
// level, each handed to the Bus behind the handle that the descriptor holds
// (chip.go). They run on the goroutine that called into the driver.
//

package chip

// #include <stdint.h>
import "C"

import (
	"errors"
	"runtime/cgo"
	"slices"
	"syscall"
	"unsafe"
)

// zesdrBusTransfer is shim.c's SPI transfer: the length bytes at data sent
// on the Bus behind the handle bus, and replaced by what came back.
// Returns 0 or a negative errno.
//
//export zesdrBusTransfer
func zesdrBusTransfer(bus C.uintptr_t, data *C.uint8_t, length C.uint16_t) C.int32_t {
	buffer := unsafe.Slice((*byte)(unsafe.Pointer(data)), int(length))
	return status(busOf(bus).Transfer(slices.Clone(buffer), buffer))
}

// zesdrBusSetLine is shim.c's GPIO level: line driven high (value not 0)
// or low on the Bus behind the handle bus. Returns 0 or a negative errno.
//
//export zesdrBusSetLine
func zesdrBusSetLine(bus C.uintptr_t, line C.int32_t, value C.uint8_t) C.int32_t {
	return status(busOf(bus).SetLine(Line(line), value != 0))
}

// busOf returns the Bus behind the handle bus.
func busOf(bus C.uintptr_t) Bus {
	return cgo.Handle(bus).Value().(Bus)
}

// status returns err as no-OS takes it: 0, the negative errno it carries,
// or -EIO for an error without one.
func status(err error) C.int32_t {
	// No error, then an errno of its own.
	if err == nil {
		return 0
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return -C.int32_t(errno)
	}
	return -C.int32_t(syscall.EIO)
}
