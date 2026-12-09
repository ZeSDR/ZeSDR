//
// doc.go: the package documentation of the spectrum engine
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

// Package spectrum is the spectrum engine's scan and the fast-lock profiles
//: fastlock, spectrum (its registers and
// counts), spectrum BANDS DWELL DELAY ... (the scan started) and spectrum
// off, each a handler that Register adds.
//
// Its interface: Register, which also stops the scan whenever its bands no
// longer are what they were: a receive LO or a rate set, receive switched
// off, the chip reset, the lease's end (ARCH-108). On a build without the
// spectrum engine it adds fastlock alone, the chip's (ARCH-131).
//
// It starts no goroutine; its handlers run on the radio's worker. It may
// use the module's packages port, net, chip, regs and control, and api.
package spectrum
