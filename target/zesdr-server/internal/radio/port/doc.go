//
// doc.go: the package documentation of the data port and the chip's life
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

// Package port is the data port and the chip's life: it makes the radio from
// its Hardware, holds the chip in reset, and is the lease's power switch,
// control.Radio, with the one lock that every write of rfic_enable takes
// (ARCH-107).
//
// Its interface: New, the Port, which reads the build's fastest DATA_CLK
// (ARCH-029); its requests (Register: reset, init, tune, eye, port,
// prbs); control.Radio's PowerUp (init in 2R2T and a tuning), TransmitOff,
// TransmitLost and PowerDown (ARCH-115's sequence and both holds,
// ARCH-108); and what the radio's packages above use: Chip, Blocks, Mode,
// Channels, Enabled, SetEnable and BothOn (rfic_enable's one writer, the
// transmit synthesizer with it), ClockMaxHz, CheckRate and RateMax (the
// rates the chip and the build take), Init, Reset, Tune, Status, Watch and
// Notify with their Changes, and Failure, which turns the radio's errors
// into the replies' codes.
//
// It starts no goroutine: its handlers run on the radio's worker,
// TransmitOff on the lease's. It may use the module's packages
// internal/radio/chip, internal/regs and internal/control, and api.
package port
