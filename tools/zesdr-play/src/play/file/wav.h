/*
 * wav.h: a WAV file's header, the samples' place in it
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
 * A WAV file to play, as the radio server's wav_tx takes it
 * (target/zesdr-server/internal/radio/iq/wav.go): RIFF and WAVE, a fmt
 * chunk of 16-bit PCM with 2 or 4 channels, I and Q of one IQ channel or of
 * two, the lower channel first, and a data chunk of whole sets; other chunks
 * passed over. A 12-bit sample is in the upper 12 bits of 16 (16 times its
 * value). Every chunk's length is checked against the bytes there before it
 * is read (what comes from outside is not trusted); nothing
 * an input claims is added in fewer than 64 bits. Its numbers are read by
 * Boost.Endian, header-only.
 */

#ifndef __ZESDR_PLAY_PLAY_FILE_WAV_H__
#define __ZESDR_PLAY_PLAY_FILE_WAV_H__

#include <cstddef>
#include <cstdint>

namespace record {

// A WAV file's ending, which tells its kind.
const char kWavEnding[] = ".wav";

// What a 12-bit sample is multiplied by in a WAV file: 2^4.
const int kWavShift = 4;

// Where a WAV file's samples are, and what they are.
struct WavData {
    size_t offset;                  // the data chunk's first byte
    size_t bytes;                   // its bytes, whole sets
    unsigned channels;              // IQ channels, 1 or 2
    uint32_t rate;                  // sets a second, as the fmt chunk states it
};

// The WAV file of `size` bytes at `data`; throws std::invalid_argument
// with what is wrong: no RIFF WAVE header, a chunk past the file's end, a
// fmt chunk that is short, not PCM, not 16 bits, not 2 or 4 channels or
// whose sizes disagree, no data chunk, a data chunk before the fmt chunk,
// or one that ends inside a set or holds none.
WavData read_wav(const uint8_t *data, size_t size);

}  // namespace record

#endif /* __ZESDR_PLAY_PLAY_FILE_WAV_H__ */
