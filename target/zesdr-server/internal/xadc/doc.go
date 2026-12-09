//
// doc.go: the package documentation of the FPGA's sensors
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

// Package xadc reads the FPGA's die temperature and its six supply
// voltages (ARCH-133, REQ-BRD-012): the Zynq's XADC, which mainline Linux's
// driver, xilinx-xadc, reads over the PS's XADC interface and offers as an
// IIO device below /sys/bus/iio/devices. No register of the gateware and
// no device of the radio's take part.
//
// Its interface: New, an XADC on a directory of IIO devices (Devices on
// the board, a test's own directory offline), and its Read, the readings
// as status's reply carries them (api.FpgaReadings), none where the
// directory holds no device named xadc. It holds no state: each Read finds
// the device and reads its files afresh.
//
// It starts no goroutine; Read runs on its caller's, status's on the
// radio's worker. It uses api alone of the module.
package xadc
