//
// doc.go: the package documentation of the self-tests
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

// Package selftest is the self-tests:
// loopback (the chip's digital loopback), tone (the chip's test tone,
// into its transmit or its receive path, or off) and loopdelay (the delay
// from TX to RX through the data port, a long request, ARCH-142), each a
// handler that Register adds; loopdelay's only on a build with the IQ
// stream (ARCH-131). loopdelay's estimate is its own: an FFT, the pulse,
// the delay and the path's figures from a window, and the figures'
// statistics.
//
// Its interface: Register.
//
// Its handlers run on the radio's worker; loopdelay's run of each test
// starts iq's sender goroutine, which ends with the run. It may use the
// module's packages port, rxtx, net, iq, chip, regs and control, and api.
package selftest
