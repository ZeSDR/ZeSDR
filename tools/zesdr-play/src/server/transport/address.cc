/*
 * address.cc: where the radio server is: its address and where it came from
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
 */

#include "server/transport/address.h"

#include <cstdlib>
#include <stdexcept>

#include "zesdr_constants.h"

namespace record {

// Where the default address came from, as a failure names it.
const char kFromDefault[] = "the default";

// A port's highest number.
const unsigned long kAddressPortMax = 65535;

// The port of a TLS address "HOST:PORT" or ":PORT"; 0 for a text that ends
// in no number from 1 to kAddressPortMax.
static uint16_t port_of(const std::string &digits)
{
    if (digits.empty() || digits.size() > 5 || digits.find_first_not_of("0123456789") != std::string::npos)
        return 0;
    const unsigned long port = std::stoul(digits);
    return port <= kAddressPortMax ? static_cast<uint16_t>(port) : 0;
}

std::string BoardAddress::text() const
{
    return (host.find(':') != std::string::npos ? "[" + host + "]" : host) + ":" + std::to_string(port);
}

BoardAddress board_address(const std::string &board, const std::string &source)
{
    // The first that is set: the device given, the environment, the
    // default.
    const char *variable = getenv(ZESDR_ADDRESS_VARIABLE);
    BoardAddress address;
    std::string text;
    if (!board.empty()) {
        text = board;
        address.source = source;
    } else if (variable && *variable) {
        text = variable;
        address.source = ZESDR_ADDRESS_VARIABLE;
    } else {
        text = ZESDR_DEFAULT_ADDRESS;
        address.source = kFromDefault;
    }
    const std::string named = text + " (" + address.source + ")";
    if (text.find('/') != std::string::npos)
        throw std::invalid_argument(named + " is a Unix socket's path, which only the board's own programs reach: "
                                            "zesdr-play takes HOST or HOST:PORT");

    // A bare host: no colon, an IPv6 address without brackets, or one in
    // brackets without a port; the server's default port.
    const size_t colon = text.rfind(':');
    const std::string host = colon == std::string::npos ? text : text.substr(0, colon);
    const bool bare = colon == std::string::npos || text.back() == ']' ||
                      (host.find(':') != std::string::npos && host.front() != '[');
    const std::string default_server = ZESDR_DEFAULT_SERVER_ADDRESS;
    address.host = bare ? text : host;
    address.port = port_of(bare ? default_server.substr(default_server.rfind(':') + 1) : text.substr(colon + 1));
    if (!address.port)
        throw std::invalid_argument(named + ": the port is no number from 1 to 65535");

    // The host without its brackets.
    if (address.host.size() >= 2 && address.host.front() == '[' && address.host.back() == ']')
        address.host = address.host.substr(1, address.host.size() - 2);
    if (address.host.empty())
        throw std::invalid_argument(named + " names no host");
    return address;
}

}  // namespace record
