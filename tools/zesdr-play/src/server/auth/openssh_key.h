/*
 * openssh_key.h: an Ed25519 key read from an OpenSSH private key file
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
 * The login's key (ARCH-105), read from the file ssh-keygen writes,
 * openssh-key-v1 in its PEM armour, by a parser of the tool's own: every
 * length is checked against what is left before it is used, so that no
 * file, whatever it claims, is read beyond its end. The one key it holds
 * must be ssh-ed25519 and without a passphrase (cipher and KDF "none"); a
 * key with one, a file cut short, a key of another type, a file others may
 * read (as OpenSSH refuses one) and one that is no OpenSSH private key are
 * refused, naming the file and the reason. The private key is kept as its
 * 32-byte seed and signs through OpenSSL; every copy of it is wiped when
 * it is no longer needed.
 */

#ifndef __ZESDR_PLAY_SERVER_AUTH_OPENSSH_KEY_H__
#define __ZESDR_PLAY_SERVER_AUTH_OPENSSH_KEY_H__

#include <string>

namespace record {

class Ed25519Key {
  public:
    // The key of the OpenSSH private key file at `path`. Throws
    // std::runtime_error, naming the file and why, for one refused.
    explicit Ed25519Key(const std::string &path);
    ~Ed25519Key();

    Ed25519Key(const Ed25519Key &) = delete;
    Ed25519Key &operator=(const Ed25519Key &) = delete;

    // The raw 32-byte public key.
    const std::string &public_key() const { return public_; }

    // The 64-byte Ed25519 signature of `message`. Throws std::runtime_error
    // when OpenSSL fails.
    std::string sign(const std::string &message) const;

  private:
    std::string seed_;              // the private key's 32-byte seed
    std::string public_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_SERVER_AUTH_OPENSSH_KEY_H__ */
