//
// doc.go: the package's doc comment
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

// Package chip is the AD9361: Analog Devices' no-OS driver, linked through
// cgo, and the platform shim it needs, SPI, GPIO and delays, which are the
// program's only C (ARCH-097). It is the only package that includes
// no-OS's headers.
//
// Its interface: Bus, the chip's SPI port and control lines, which no-OS's
// shim reaches; Board, the board's Bus, which opens the SPI device and the
// GPIO chip and holds RESETB low (ARCH-108, -113); and Chip, the chip behind a
// Bus with the driver's calls: the hold in reset and the reset's pulse, the
// driver's initialisation with the board's parameters, the data port LVDS
// (ARCH-132), the chip's registers and its product ID, and the driver's
// functions that the radio's packages call (the LOs, rates, bandwidths, gains,
// the state machine, the test tone and loopback, the fast-lock profiles, the
// data port's delays). The Bus is an interface, so that a model of the chip
// can stand in for the SPI port.
//
// Upstream's ad9361_init does not remove the SPI and GPIO descriptors it
// made when it fails, so each failed Init leaves a few bytes of C's memory
// behind; no-OS is used as it is.
//
// It starts no goroutine. A Chip is used by one goroutine at a time, the
// radio's worker; the Bus's methods run on the goroutine that called into
// the driver. It uses no package of the module.
package chip
