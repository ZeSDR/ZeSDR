/*
 * wav.cc: a WAV file's header read, every length checked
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

#include "play/file/wav.h"

#include <boost/endian/conversion.hpp>

#include <cstring>
#include <stdexcept>
#include <string>

namespace record {

// RIFF's header ("RIFF", its size, "WAVE") and a chunk's (its ID and size).
const size_t kRiffHeader = 12;
const size_t kChunkHeader = 8;
// The fmt chunk: its fields' offsets and its least size, PCM's code, a
// sample's bits, the WAV channels an IQ channel takes (I and Q).
const size_t kFmtChannels = 2, kFmtRate = 4, kFmtByteRate = 8, kFmtAlign = 12, kFmtBits = 14, kFmtSize = 16;
const unsigned kFormatPcm = 1;
const unsigned kWavBits = 16;
const unsigned kWavParts = 2;
const unsigned kWavChannelsMax = 2;

// A little-endian number of 16 or 32 bits at `p`, as RIFF lays them out.
static uint32_t le16(const uint8_t *p) { return boost::endian::load_little_u16(p); }
static uint32_t le32(const uint8_t *p) { return boost::endian::load_little_u32(p); }

// A refusal with its reason.
[[noreturn]] static void refused(const std::string &why)
{
    throw std::invalid_argument("is no WAV file of 16-bit PCM IQ samples: " + why);
}

// The fmt chunk of `size` bytes at `p`, into `wav`.
static void read_format(const uint8_t *p, size_t size, WavData *wav)
{
    if (size < kFmtSize)
        refused("the fmt chunk is short");
    const unsigned n = le16(p + kFmtChannels);
    const uint32_t rate = le32(p + kFmtRate);
    if (le16(p) != kFormatPcm)
        refused("not PCM");
    if (le16(p + kFmtBits) != kWavBits)
        refused("not 16 bits a sample");
    if (n != kWavParts && n != kWavParts * kWavChannelsMax)
        refused("not 2 or 4 channels (I and Q of one or two channels)");
    if (le16(p + kFmtAlign) != n * kWavBits / 8 || le32(p + kFmtByteRate) != uint64_t(rate) * n * kWavBits / 8)
        refused("the fmt chunk's sizes disagree");
    wav->channels = n / kWavParts;
    wav->rate = rate;
}

WavData read_wav(const uint8_t *data, size_t size)
{
    // RIFF and WAVE.
    if (size < kRiffHeader || memcmp(data, "RIFF", 4) != 0 || memcmp(data + 8, "WAVE", 4) != 0)
        refused("no RIFF WAVE header");
    WavData wav = {0, 0, 0, 0};
    for (size_t at = kRiffHeader;;) {
        // A chunk's header, its size within the file.
        if (size - at < kChunkHeader)
            refused("no data chunk");
        const uint8_t *id = data + at;
        const uint64_t length = le32(data + at + 4);
        at += kChunkHeader;
        if (length > size - at)
            refused("a chunk runs past the file's end");

        // The format, the samples, or a chunk passed over with its pad.
        if (!memcmp(id, "fmt ", 4)) {
            read_format(data + at, length, &wav);
        } else if (!memcmp(id, "data", 4)) {
            if (!wav.channels)
                refused("the data chunk before the fmt chunk");
            const size_t set = wav.channels * kWavParts * kWavBits / 8;
            if (length % set)
                refused("the data chunk ends inside a sample set");
            if (!length)
                refused("the data chunk holds no sample set");
            wav.offset = at;
            wav.bytes = length;
            return wav;
        }
        const uint64_t next = at + length + (length & 1);
        if (next > size)
            refused("a chunk's pad runs past the file's end");
        at = next;
    }
}

}  // namespace record
