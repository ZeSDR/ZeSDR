//
// doc.go: the package documentation of the network path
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

// Package net is the network path: the
// slots, each read, bound to Linux on the board, sent to a computer on the
// network or to the client's own computer (a slot whose user the build
// leaves out never bound, ARCH-131), and switched off; the shared
// path's settings and counts (net), its MTUs (net mtu) and its bursts (net
// burst); each a handler that Register adds.
//
// Its interface: Register, which also switches every slot off at a lease's
// end (ARCH-108); Slots and SlotOn, which the radio's packages above read.
//
// It starts no goroutine; its handlers run on the radio's worker. It may
// use the module's packages port, regs and control, and api.
package net
