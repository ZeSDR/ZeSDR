/*
 * login.h: the login: a key's answer to the challenge, or a token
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
 * Which credential logs in, as the design's command line has it: -k/--key
 * wins over [server] key, and a token is then not used; else [server] key,
 * else [server] token; without any of them, ~/.ssh/id_ed25519, as zesdr's
 * default. A key's login signs, with the Ed25519 key, the bytes of
 * "zesdr.v1 login", a zero byte, the server's 32-byte nonce for this
 * connection, the SHA-256 of the certificate the client pinned, and the
 * agreed subprotocol (ARCH-105), exactly as the Python library signs them
 * (host/zesdr_client/board.py); a token goes as it is (ARCH-106). The key
 * file is read when the login is made, before any connection, so that an
 * unusable key ends the tool before it reaches the board.
 */

#ifndef __ZESDR_PLAY_SERVER_AUTH_LOGIN_H__
#define __ZESDR_PLAY_SERVER_AUTH_LOGIN_H__

#include <memory>
#include <string>

#include "server/auth/openssh_key.h"
#include "settings/settings.h"
#include "zesdr.pb.h"

namespace record {

class Login {
  public:
    // The credential of [server] (`server`) and -k (`key_option`, "": not
    // given), its key read. Throws std::runtime_error for a key file
    // refused (openssh_key.h).
    Login(const ServerSettings &server, const std::string &key_option);

    // The LoginRequest for the server's `nonce`, the pinned certificate's
    // SHA-256 `certificate` (32 bytes) and the agreed `subprotocol`.
    zesdr::v1::LoginRequest request(const std::string &nonce, const std::string &certificate,
                                    const std::string &subprotocol) const;

    // The credential as the start shows it: "the key FILE" or "a token".
    std::string shown() const;

  private:
    std::string key_path_;          // "": a token
    std::unique_ptr<Ed25519Key> key_;
    std::string token_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_SERVER_AUTH_LOGIN_H__ */
