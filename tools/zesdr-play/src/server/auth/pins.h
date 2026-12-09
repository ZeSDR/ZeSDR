/*
 * pins.h: the board's certificate pinned by its SHA-256 (ARCH-110)
 *
 * Copyright (c) 2026 Milosch Meriac <meriac@bitqan.ae>
 *    developed at Bitqan Systems Design (bitqan.ae)
 *         From Idea to Manufacturable Product
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * SPDX-License-Identifier: Apache-2.0
 *
 * The file of pins is the Python library's, ~/.config/zesdr/known_boards,
 * in its form (host/zesdr_client/transport.py), so that a board pinned
 * once is pinned for both: a line per board, its name HOST:PORT (the host
 * in lower case, an IPv6 one in brackets), a space and the SHA-256 of its
 * certificate's DER in 64 lower-case hex digits; a line that begins with #
 * is a comment. The first line that names the board is its pin. A board
 * with a pin must show that certificate; one without is pinned only by the
 * fingerprint the user accepted, which must be the one it shows, and the
 * pin is then appended in one write.
 */

#ifndef __ZESDR_PLAY_SERVER_AUTH_PINS_H__
#define __ZESDR_PLAY_SERVER_AUTH_PINS_H__

#include <cstdint>
#include <string>

namespace record {

// Whether `digits` is a certificate's SHA-256 as a user gives it, to pin a
// board by ([server] fingerprint, --fingerprint): 64 hex digits, either case.
bool is_fingerprint(const std::string &digits);

// The file of pins in the home directory.
std::string known_boards();

// The board's name in the file of pins: HOST:PORT, the host in lower case,
// an IPv6 host in brackets.
std::string pin_name(const std::string &host, uint16_t port);

// Compares the certificate's `fingerprint` (lower-case hex) with the pin of
// `name` in the file `path`, and with `given` (the fingerprint the user
// gave, hex, either case; "": none), which, given, must be the
// certificate's whether a pin exists or not; with no pin, and `given` the
// same fingerprint, appends it, the file and its directory made where
// missing. Throws std::runtime_error, naming what it saw and how to check
// it, for another certificate, a fingerprint given that is not the
// certificate's, a board not pinned and not given, a damaged line or a
// file that cannot be read or written.
void check_pin(const std::string &path, const std::string &name, const std::string &fingerprint,
               const std::string &given);

}  // namespace record

#endif /* __ZESDR_PLAY_SERVER_AUTH_PINS_H__ */
