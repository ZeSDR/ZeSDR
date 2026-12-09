//
// count.go: a 32-bit count of the gateware extended to 64 bits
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

// The gateware's counts are 32-bit registers that wrap; a reply carries
// a count in 64 bits. A Count extends one across its reads: each read
// adds what the register moved since the read before, modulo 2^32. It
// takes its register as one that only counts up while it counts: a clear
// that the server makes or waits for is told to it (Zeroed, Clear), and
// any other clear of the register (a slot's slot_<n>_clear, written by a
// reg write) is read as a step up to the next wrap.

package port

import "zesdr-server/internal/regs"

// Count is a 32-bit count register extended to 64 bits across its reads.
// Its zero value is no count: NewCount makes one. It holds no lock: it is
// read on the radio's worker alone.
type Count struct {
	reg regs.ReadOnly32
	// last is the register's value at the last read, total the extended
	// count then.
	last  uint32
	total uint64
}

// NewCount returns the count of reg, counted from the register's 0: its
// first Read is the register's value.
func NewCount(reg regs.ReadOnly32) Count {
	return Count{reg: reg}
}

// Read reads the register and returns the count extended to 64 bits:
// the count before and what the register moved since, modulo 2^32.
func (c *Count) Read() uint64 {
	value := c.reg.Read()
	c.total += uint64(value - c.last)
	c.last = value
	return c.total
}

// Clear counts from now on: the next Read returns what the register
// moved since this call.
func (c *Count) Clear() {
	c.last, c.total = c.reg.Read(), 0
}

// Zeroed counts from the register's own clear to 0, which the gateware
// made: the next Read returns the register's value.
func (c *Count) Zeroed() {
	c.last, c.total = 0, 0
}
