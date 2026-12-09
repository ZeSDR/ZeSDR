//
// doc.go: the package documentation of receive and transmit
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

// Package rxtx is receive and transmit:
// info, status, ensm, reg (read and write), the LOs, rates, bandwidths
// and gains (rx and tx, read and set), and enable, each a handler that
// Register adds.
//
// Its interface: Register; status answers with the FPGA's readings from
// the XADC it is given beside the chip's state (ARCH-133). Get, Set and
// Check, a setting read, set and checked as rx and tx do, and Device, the
// chip's name, for selftest's loopdelay (ARCH-142). A rate is
// checked against the chip's and the build's limits (port.CheckRate)
// before anything is written; info gives the build's fastest DATA_CLK
// with the fastest rates (ARCH-029). A receive LO or a rate set tells the
// radio's other packages (port.ChangeRxTuned), so that a scan whose bands
// it moves stops.
//
// It starts no goroutine; its handlers run on the radio's worker. It may
// use the module's packages port, chip, regs, xadc and control, and api.
package rxtx
