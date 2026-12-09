/*
 * address.h: where the radio server is: its address and where it came from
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
 * The server's address by ARCH-101's order, as the Python library takes it
 * (host/zesdr_client/transport.py): the device given (-d, else [server]
 * device), as zesdr's --device takes it, else the environment's ZESDR_ADDRESS,
 * else the clients' default, localhost:443 (the shared constants). HOST:PORT,
 * or a bare HOST on port 443; an IPv6 host in brackets, with or without a
 * port. A Unix socket's path, which the board's own programs use, is refused:
 * zesdr-play runs on a computer and reaches the server over TLS.
 */

#ifndef __ZESDR_PLAY_SERVER_TRANSPORT_ADDRESS_H__
#define __ZESDR_PLAY_SERVER_TRANSPORT_ADDRESS_H__

#include <cstdint>
#include <string>

namespace record {

struct BoardAddress {
    std::string host;               // a name or an IP address, an IPv6 one without brackets
    uint16_t port;
    std::string source;             // where it came from, as a failure names it

    // HOST:PORT, an IPv6 host in brackets: what a message shows.
    std::string text() const;
};

// The address of `board`, given by `source` ("-d", "[server] device"; a
// `board` of "": not given). Throws std::invalid_argument, naming the
// address and its source, for a port that is no number from 1 to 65535, a
// Unix socket's path or no host.
BoardAddress board_address(const std::string &board, const std::string &source);

}  // namespace record

#endif /* __ZESDR_PLAY_SERVER_TRANSPORT_ADDRESS_H__ */
