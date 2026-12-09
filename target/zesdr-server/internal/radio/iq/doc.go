//
// doc.go: the package documentation of the IQ stream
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

// Package iq is the IQ stream: stream
// (its settings and counts), stream rx, tx, idle and duplex, and WAV files
// sent, received, or both in full duplex over the on-board link (wav tx,
// rx and duplex), each a handler that Register adds.
//
// Its interface: Register, which also switches the stream's transmit off
// at a holder's loss (port.ChangeTransmitOff) and the whole stream at a
// lease's end (ARCH-108). On a build without the IQ stream it adds
// nothing (ARCH-131). And the full-duplex pipeline that loopdelay drives
// (ARCH-142): Duplex, made by NewDuplex, its SetsMax, Run, State and
// Restore, a run's words DuplexRun, its result DuplexResult, of
// DuplexBatch and DuplexEnd, and DuplexState; the link and the packing
// are its own.
//
// Its handlers run on the radio's worker, a WAV run on a socket of its own
// for the run's time. Duplex.Run runs on its caller's goroutine, on a
// socket of its own, and starts one goroutine, its sender, which ends
// before Run returns. It may use the module's packages port, rxtx, net,
// chip, regs, control and config, and api.
package iq
