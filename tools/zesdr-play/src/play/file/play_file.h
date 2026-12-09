/*
 * play_file.h: the file played: mapped, its kind told by its name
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
 * The file [play] names, mapped into memory whole and read in place: a
 * 16-bit WAV (play/file/wav.h) or a recording's .sc16 (play/file/sc16.h),
 * told by its ending. Both hold 16-bit I and Q, little-endian, a set's
 * channels one after the other, the lower first; twelve_bit() gives a sample
 * in the port's 12 bits, as the format packs it (iq_format.h): divided by
 * the file's scale, rounded half away from zero as the server's wav_tx
 * rounds, and clipped to the 12 bits. The file's length is checked against
 * what its header or its description claims before a sample is read.
 */

#ifndef __ZESDR_PLAY_PLAY_FILE_PLAY_FILE_H__
#define __ZESDR_PLAY_PLAY_FILE_PLAY_FILE_H__

#include <cstddef>
#include <cstdint>
#include <cstring>
#include <string>

namespace record {

// A file's samples are read as the x86-64 host holds a 16-bit number,
// least significant byte first, as the files have them (FMT-002).
static_assert(__BYTE_ORDER__ == __ORDER_LITTLE_ENDIAN__, "the files' samples are read as a little-endian host does");

class PlayFile {
  public:
    // Opens and maps `path`. Throws std::runtime_error naming the file and
    // what is wrong: an ending other than .wav or .sc16, a file that cannot
    // be opened or mapped, a header or a description refused, a length
    // other than its sets'.
    explicit PlayFile(const std::string &path);
    ~PlayFile();

    PlayFile(const PlayFile &) = delete;
    PlayFile &operator=(const PlayFile &) = delete;

    // Refuses a file whose rate is not `rate` or whose channels are not
    // `channels`: throws std::runtime_error naming both of what differs.
    void check(double rate, unsigned channels) const;

    const std::string &path() const { return path_; }
    const char *kind() const { return kind_; }       // "WAV" or "sc16"
    unsigned channels() const { return channels_; }
    double rate() const { return rate_; }
    uint64_t sets() const { return sets_; }

    // Set `set`'s `part`, 0 to 2 x channels() - 1 (I, then Q, of each
    // channel), in the port's 12 bits.
    int16_t twelve_bit(uint64_t set, unsigned part) const
    {
        int16_t x;
        memcpy(&x, samples_ + (set * channels_ * 2 + part) * sizeof x, sizeof x);
        return to_twelve_bit(x);
    }

  private:
    int16_t to_twelve_bit(int16_t x) const;

    std::string path_;
    const char *kind_;
    uint8_t *mapped_;
    size_t size_;
    const uint8_t *samples_;        // the first set
    unsigned channels_;
    double rate_;
    uint64_t sets_;
    int shift_;                     // a 12-bit sample is 2^shift_ times its value in the file
};

}  // namespace record

#endif /* __ZESDR_PLAY_PLAY_FILE_PLAY_FILE_H__ */
