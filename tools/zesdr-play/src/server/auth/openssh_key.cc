/*
 * openssh_key.cc: an Ed25519 key read from an OpenSSH private key file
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
 * The format, as OpenSSH's PROTOCOL.key gives it: the magic
 * "openssh-key-v1" and a zero byte; the cipher's name, the KDF's name and
 * its options, each a string; the number of keys, a 32-bit number; each
 * public key, a string; then the private part, a string: two equal check
 * numbers, and per key its type, its public key (a string of 32 bytes),
 * its private key (a string of 64 bytes, the seed and the public key) and
 * its comment, then padding 1, 2, 3, ... to the cipher's block. A string
 * is its length, a 32-bit number most significant byte first, then its
 * bytes.
 */

#include "server/auth/openssh_key.h"

#include <arpa/inet.h>
#include <sys/stat.h>

#include <openssl/crypto.h>
#include <openssl/evp.h>

#include <cctype>
#include <cerrno>
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <memory>
#include <stdexcept>

#include "util/common.h"

namespace record {

const char kKeyBegin[] = "-----BEGIN OPENSSH PRIVATE KEY-----";
const char kKeyEnd[] = "-----END OPENSSH PRIVATE KEY-----";
const char kKeyMagic[] = "openssh-key-v1";          // and its zero byte
const char kKeyNone[] = "none";                     // no cipher, no KDF: no passphrase
const char kKeyType[] = "ssh-ed25519";
const size_t kKeyFileMax = 16 << 10;                // a key file of any type is smaller
const size_t kKeyPublicSize = 32;
const size_t kKeyPrivateSize = 64;                  // the seed, then the public key
const size_t kKeySeedSize = 32;
const size_t kKeySignatureSize = 64;
const size_t kKeyBlockSize = 8;                     // the padding's block without a cipher
const mode_t kKeyPrivateBits = 077;                 // a mode OpenSSH refuses too

// A string wiped when it goes.
struct Secret {
    std::string bytes;
    ~Secret() { OPENSSL_cleanse(&bytes[0], bytes.size()); }
};

// The fields of the key's bytes, read in turn, each checked against what is
// left; a field that is not there throws, naming the file as cut short.
class KeyReader {
  public:
    KeyReader(const std::string &bytes, const std::string &path) : bytes_(bytes), at_(0), path_(path) {}

    // A 32-bit number, most significant byte first: network order.
    uint32_t number()
    {
        uint32_t wire;
        memcpy(&wire, take(sizeof wire).data(), sizeof wire);
        return ntohl(wire);
    }

    // A string: its length, then that many bytes.
    std::string string() { return take(number()); }

    // `n` bytes.
    std::string take(size_t n)
    {
        if (n > bytes_.size() - at_)
            throw std::runtime_error(path_ + " is cut short: it is no whole OpenSSH private key");
        const std::string field = bytes_.substr(at_, n);
        at_ += n;
        return field;
    }

    size_t left() const { return bytes_.size() - at_; }

  private:
    const std::string &bytes_;
    size_t at_;
    const std::string &path_;
};

// The file's bytes, readable by its owner alone and no larger than a key
// file is.
static void read_file(const std::string &path, Secret *text)
{
    // Its mode first, as OpenSSH checks it.
    struct stat s;
    if (stat(path.c_str(), &s) < 0)
        system_error(path);
    if (s.st_mode & kKeyPrivateBits)
        throw std::runtime_error(path + " may be read by others: chmod 600 " + path);

    // Its bytes, at most one more than a key file holds.
    FILE *file = fopen(path.c_str(), "re");
    if (!file)
        system_error(path);
    text->bytes.resize(kKeyFileMax + 1);
    const size_t got = fread(&text->bytes[0], 1, text->bytes.size(), file);
    const bool failed = ferror(file);
    const int error = errno;
    fclose(file);
    errno = error;
    if (failed)
        system_error(path);
    text->bytes.resize(got);
    if (got > kKeyFileMax)
        throw std::runtime_error(path + " is no OpenSSH private key: larger than any is");
}

// The base64 between the armour's lines, decoded; white space within it
// skipped.
static void unarmour(const std::string &path, const std::string &text, Secret *bytes)
{
    // The armour.
    const std::string refused = path + " is no OpenSSH private key (ssh-keygen -t ed25519 writes one)";
    const size_t begin = text.find(kKeyBegin);
    const size_t end = text.find(kKeyEnd);
    if (begin == std::string::npos || end == std::string::npos || end < begin)
        throw std::runtime_error(refused);

    // Its base64, whole quads alone.
    Secret base64;
    for (size_t i = begin + strlen(kKeyBegin); i < end; ++i)
        if (!isspace(static_cast<unsigned char>(text[i])))
            base64.bytes += text[i];
    if (base64.bytes.empty() || base64.bytes.size() % 4)
        throw std::runtime_error(path + " is cut short: it is no whole OpenSSH private key");

    // Decoded, its padding taken off.
    bytes->bytes.resize(base64.bytes.size() / 4 * 3);
    const int n = EVP_DecodeBlock(reinterpret_cast<unsigned char *>(&bytes->bytes[0]),
                                  reinterpret_cast<const unsigned char *>(base64.bytes.data()),
                                  static_cast<int>(base64.bytes.size()));
    if (n < 0)
        throw std::runtime_error(refused);
    const size_t padding = base64.bytes.back() != '=' ? 0 : base64.bytes[base64.bytes.size() - 2] == '=' ? 2 : 1;
    bytes->bytes.resize(static_cast<size_t>(n) - padding);
}

// The public key of the key's public string: its type, then 32 bytes.
static std::string public_of(const std::string &path, const std::string &blob)
{
    KeyReader reader(blob, path);
    const std::string type = reader.string();
    if (type != kKeyType)
        throw std::runtime_error(path + " holds a key of the type " + type + ", not " + kKeyType +
                                 ": the login takes an Ed25519 key");
    const std::string key = reader.string();
    if (key.size() != kKeyPublicSize || reader.left())
        throw std::runtime_error(path + " holds no sound " + kKeyType + " public key");
    return key;
}

Ed25519Key::Ed25519Key(const std::string &path)
{
    // The file, its armour, its bytes.
    Secret text, bytes;
    read_file(path, &text);
    unarmour(path, text.bytes, &bytes);
    KeyReader reader(bytes.bytes, path);

    // The header: the magic, no passphrase, one key.
    if (reader.take(sizeof kKeyMagic) != std::string(kKeyMagic, sizeof kKeyMagic))
        throw std::runtime_error(path + " is no OpenSSH private key: its magic is not " + kKeyMagic);
    const std::string cipher = reader.string(), kdf = reader.string();
    reader.string();                                // the KDF's options, none without one
    if (cipher != kKeyNone || kdf != kKeyNone)
        throw std::runtime_error(path + " has a passphrase (its key is encrypted with " + cipher +
                                 "), and zesdr-play reads a key without one");
    const uint32_t keys = reader.number();
    if (keys != 1)
        throw std::runtime_error(path + " holds " + std::to_string(keys) + " keys, not one");
    public_ = public_of(path, reader.string());

    // The private part, whole: its check numbers, the key again, its seed.
    Secret part;
    part.bytes = reader.string();
    if (reader.left())
        throw std::runtime_error(path + " has bytes behind its key: it is no sound OpenSSH private key");
    KeyReader inner(part.bytes, path);
    const uint32_t check = inner.number();
    if (inner.number() != check)
        throw std::runtime_error(path + " is damaged: its check numbers differ");
    if (inner.string() != kKeyType || inner.string() != public_)
        throw std::runtime_error(path + " is damaged: its private part holds another key than its public one");
    Secret secret;
    secret.bytes = inner.string();
    if (secret.bytes.size() != kKeyPrivateSize || secret.bytes.compare(kKeySeedSize, kKeyPublicSize, public_))
        throw std::runtime_error(path + " is damaged: its private key is not " + std::to_string(kKeyPrivateSize) +
                                 " bytes ending in its public key");
    inner.string();                                 // the comment

    // The padding: 1, 2, 3, ... up to the block.
    const size_t padding = inner.left();
    const std::string pad = inner.take(padding);
    for (size_t i = 0; i < padding; ++i)
        if (padding >= kKeyBlockSize || uint8_t(pad[i]) != i + 1)
            throw std::runtime_error(path + " is damaged: its padding is not OpenSSH's");
    seed_ = secret.bytes.substr(0, kKeySeedSize);

    // The seed's own public key the file's, so that a file whose halves
    // disagree signs nothing.
    std::unique_ptr<EVP_PKEY, decltype(&EVP_PKEY_free)> key(
        EVP_PKEY_new_raw_private_key(EVP_PKEY_ED25519, nullptr, reinterpret_cast<const unsigned char *>(seed_.data()),
                                     seed_.size()),
        EVP_PKEY_free);
    unsigned char derived[kKeyPublicSize];
    size_t length = sizeof derived;
    if (!key || EVP_PKEY_get_raw_public_key(key.get(), derived, &length) != 1 || length != kKeyPublicSize ||
        public_.compare(0, kKeyPublicSize, reinterpret_cast<const char *>(derived), length)) {
        OPENSSL_cleanse(&seed_[0], seed_.size());
        throw std::runtime_error(path + " is damaged: its private key is not its public key's");
    }
}

Ed25519Key::~Ed25519Key()
{
    OPENSSL_cleanse(&seed_[0], seed_.size());
}

std::string Ed25519Key::sign(const std::string &message) const
{
    // The key, then the signature of the whole message (Ed25519 takes no
    // digest of its own).
    std::unique_ptr<EVP_PKEY, decltype(&EVP_PKEY_free)> key(
        EVP_PKEY_new_raw_private_key(EVP_PKEY_ED25519, nullptr, reinterpret_cast<const unsigned char *>(seed_.data()),
                                     seed_.size()),
        EVP_PKEY_free);
    std::unique_ptr<EVP_MD_CTX, decltype(&EVP_MD_CTX_free)> context(EVP_MD_CTX_new(), EVP_MD_CTX_free);
    std::string signature(kKeySignatureSize, '\0');
    size_t length = signature.size();
    if (!key || !context || EVP_DigestSignInit(context.get(), nullptr, nullptr, nullptr, key.get()) != 1 ||
        EVP_DigestSign(context.get(), reinterpret_cast<unsigned char *>(&signature[0]), &length,
                       reinterpret_cast<const unsigned char *>(message.data()), message.size()) != 1 ||
        length != kKeySignatureSize)
        throw std::runtime_error("the login's signature failed in OpenSSL");
    return signature;
}

}  // namespace record
