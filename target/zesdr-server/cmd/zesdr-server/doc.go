//
// doc.go: the package documentation of the board's entry point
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

// Zesdr-server is the radio's one program on the board, the server alone
// (ARCH-096), without HTTP/2. Run as zesdr-server it is the server; run as
// zesdr, the link to it in its container's root, it makes the four
// credential calls of the image's zesdr-credential (ARCH-113). It links
// no-OS through cgo, is built for the board statically by make
// zesdr-server, and runs as the container on the card that make
// zesdr-server-card builds.
//
// Its interface is its command line: --version prints its name, as it was
// called, and its version; called as zesdr-server, with the options
// --listen, --ntp and --www and their variables (ARCH-100, ARCH-101), it
// is the server until SIGTERM or SIGINT: the radio's lock, the chip held
// in reset, the register blocks, the Unix sockets and the web's (HTTPS on
// each TLS WebSocket's address, the redirect on port 80 beside it), the
// state on the card and in the board's store with the TLS certificate,
// whose fingerprint it logs,
// the lease, the radio's packages and the web server.
// Called as zesdr, with --device ADDRESS and ZESDR_ADDRESS (a Unix
// socket's path alone), it makes one of token mint --expires D, password
// set (the password on standard input), key add (a key's OpenSSH line on
// standard input) and clock reset, and prints the reply's JSON line
// (credential.go).
//
// Its goroutines: the main one, which waits for the signal; the clock's;
// one per Unix socket's and per web listener; and those of
// internal/control, internal/transport and internal/web.
//
// It may use every package of the module (ARCH-099).
package main
