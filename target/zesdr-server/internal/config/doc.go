//
// doc.go: the package documentation of the server's and the client's
// configuration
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

// Package config is where the radio server binds and where its clients
// connect, and where the server keeps its state (ARCH-101, ARCH-111).
//
// An address is taken from three sources, the first that is set, in one
// order for both sides: the command line (the server's --listen,
// repeatable; the client's --device), the environment (ZESDR_ADDRESS; on the
// board the container's process.env), then the defaults. ServerFlags and
// ClientFlags declare the options on a flag.FlagSet and resolve them; a
// value that does not parse is refused, naming its option or variable, and
// an Address that cannot be reached names itself, its source and the two
// ways to give another (Address.ConnectError).
//
// Paths names the server's files in its three places: its directory on the
// card, its folder of the board's store and /run/zesdr in memory; it
// writes them until the stop closes it (ARCH-111, ARCH-117).
//
// The shared constants, zesdr_constants.go, are generated from
// bitqan/common/shared_constants.py by the gateware release's generator
// (ARCH-098): the
// defaults and the variables' names, the session's figures and the guards'
// limits (ARCH-107, ARCH-114), which the Python client reads from the same
// description.
//
// Doubling is the delay that doubles with each failure in a row, up to a
// most, which the web password's delay and the clock's retry share.
//
// It has no goroutine and uses no package of the module.
package config
