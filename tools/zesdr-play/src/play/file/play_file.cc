/*
 * play_file.cc: the file played, mapped and checked, its samples in 12 bits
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

#include "play/file/play_file.h"

#include <fcntl.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <unistd.h>

#include <algorithm>
#include <cerrno>
#include <cstring>
#include <stdexcept>

#include "iq_format.h"
#include "layout/stream_layout.h"
#include "play/file/sc16.h"
#include "play/file/wav.h"

namespace record {

// A sample's bytes in a file: 16 bits each of I and Q.
const size_t kFileSampleSize = 4;
// The port's sample's ends: 12 bits, two's complement.
const int kTwelveBitMax = (1 << (IQ_SAMPLE_I_BITS - 1)) - 1;
const int kTwelveBitMin = -(1 << (IQ_SAMPLE_I_BITS - 1));

// Whether `text` ends with `ending`.
static bool ends_with(const std::string &text, const char *ending)
{
    const size_t n = strlen(ending);
    return text.size() >= n && text.compare(text.size() - n, n, ending) == 0;
}

// A system call's failure on `path`, with errno's text.
[[noreturn]] static void failed(const std::string &path, const char *what)
{
    throw std::runtime_error(path + ": " + what + ": " + strerror(errno));
}

PlayFile::PlayFile(const std::string &path)
    : path_(path), kind_(nullptr), mapped_(nullptr), size_(0), samples_(nullptr), channels_(0), rate_(0), sets_(0),
      shift_(0)
{
    // Its kind, by its ending.
    const bool wav = ends_with(path, kWavEnding);
    if (!wav && !ends_with(path, kSc16Ending))
        throw std::runtime_error(path + ": a file to play ends with .wav or .sc16");
    kind_ = wav ? "WAV" : "sc16";

    // The file mapped whole, read only.
    const int fd = open(path.c_str(), O_RDONLY | O_CLOEXEC);
    if (fd < 0)
        failed(path, "open");
    struct stat st;
    if (fstat(fd, &st) < 0) {
        const int error = errno;
        close(fd);
        errno = error;
        failed(path, "fstat");
    }
    if (!S_ISREG(st.st_mode)) {
        close(fd);
        throw std::runtime_error(path + " is not a regular file");
    }
    size_ = static_cast<size_t>(st.st_size);
    if (!size_) {
        close(fd);
        throw std::runtime_error(path + " is empty");
    }
    void *mapped = mmap(nullptr, size_, PROT_READ, MAP_PRIVATE, fd, 0);
    close(fd);
    if (mapped == MAP_FAILED)
        failed(path, "mmap");
    mapped_ = static_cast<uint8_t *>(mapped);

    // Its samples: where they are, how many, at which rate; the mapping
    // given back when the file is refused.
    try {
        if (wav) {
            const WavData w = read_wav(mapped_, size_);
            samples_ = mapped_ + w.offset;
            channels_ = w.channels;
            rate_ = w.rate;
            sets_ = w.bytes / (kFileSampleSize * w.channels);
            shift_ = kWavShift;
        } else {
            const Sc16Data s = read_sc16(path);
            if (s.sets > size_ / kFileSampleSize / s.channels || s.sets * kFileSampleSize * s.channels != size_)
                throw std::invalid_argument("is " + std::to_string(size_) + " bytes, and " + s.description + " says " +
                                            std::to_string(s.sets) + " sets of " + std::to_string(s.channels) +
                                            " channels");
            samples_ = mapped_;
            channels_ = s.channels;
            rate_ = s.rate;
            sets_ = s.sets;
            shift_ = kStreamShift;
        }
    } catch (const std::invalid_argument &e) {
        munmap(mapped_, size_);
        throw std::runtime_error(path + " " + e.what());
    }
}

PlayFile::~PlayFile()
{
    munmap(mapped_, size_);
}

void PlayFile::check(double rate, unsigned channels) const
{
    // Each that differs, named with both values.
    std::string differs;
    if (rate_ != rate)
        differs = "its rate is " + std::to_string(static_cast<uint64_t>(rate_)) + " Hz, the settings' " +
                  std::to_string(static_cast<uint64_t>(rate)) + " Hz";
    if (channels_ != channels)
        differs += (differs.empty() ? "" : "; ") + std::string("it holds ") + std::to_string(channels_) +
                   " channel" + (channels_ > 1 ? "s" : "") + ", [play] channels name " + std::to_string(channels);
    if (!differs.empty())
        throw std::runtime_error(path_ + " does not fit the settings: " + differs);
}

int16_t PlayFile::to_twelve_bit(int16_t x) const
{
    // Divided by the scale, half away from zero, then clipped.
    const int half = 1 << (shift_ - 1);
    const int rounded = (x >= 0 ? x + half : x - half) / (1 << shift_);
    return static_cast<int16_t>(std::min(kTwelveBitMax, std::max(kTwelveBitMin, rounded)));
}

}  // namespace record
