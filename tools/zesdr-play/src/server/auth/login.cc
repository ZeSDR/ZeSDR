/*
 * login.cc: the login: a key's answer to the challenge, or a token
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

#include "server/auth/login.h"

#include "util/common.h"

namespace record {

// The login's key by default, below the home directory.
const char kLoginDefaultKey[] = "~/.ssh/id_ed25519";

// What a key's login signs in front of the nonce: the protocol's package,
// " login" and a zero byte ("zesdr.v1 login\0", the .proto's KeyLogin).
static std::string login_context()
{
    return zesdr::v1::ClientMessage::descriptor()->file()->package() + " login" + std::string(1, '\0');
}

Login::Login(const ServerSettings &server, const std::string &key_option)
{
    // The credential: -k, then the file's key, then its token, then the
    // default key.
    if (!key_option.empty())
        key_path_ = key_option;
    else if (!server.key.empty())
        key_path_ = server.key;
    else if (!server.token.empty())
        token_ = server.token;
    else
        key_path_ = kLoginDefaultKey;

    // A key's file read now.
    if (!key_path_.empty())
        key_.reset(new Ed25519Key(expand_home(key_path_)));
}

zesdr::v1::LoginRequest Login::request(const std::string &nonce, const std::string &certificate,
                                       const std::string &subprotocol) const
{
    zesdr::v1::LoginRequest login;
    if (!key_) {
        login.set_token(token_);
        return login;
    }
    zesdr::v1::KeyLogin *key = login.mutable_key();
    key->set_public_key(key_->public_key());
    key->set_signature(key_->sign(login_context() + nonce + certificate + subprotocol));
    return login;
}

std::string Login::shown() const
{
    return key_ ? "the key " + key_path_ : "a token";
}

}  // namespace record
