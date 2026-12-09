/*
 * writer.h: one file, of one stream or several interleaved, in a thread
 * of its own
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
 * A file and the streams in it: each through a Channel (its zeros, its
 * interpolation) to the file's rate; one stream's samples as they are,
 * several (`multiplex`) interleaved sample by sample, channel 0 first
 * (I0 Q0 I1 Q1 ...), as far as every stream has samples. The streams of a
 * file are at one rate and stay aligned: the zeros keep every gap's place
 * and the interpolation has no delay. A write that fails ends the file
 * there: the flag the Writer was given is raised, which ends the take, and
 * samples() is what the file holds.
 */

#ifndef __ZESDR_PLAY_OUTPUT_WRITER_H__
#define __ZESDR_PLAY_OUTPUT_WRITER_H__

#include <atomic>
#include <cstdint>
#include <string>
#include <thread>
#include <utility>
#include <vector>

#include "output/channel.h"
#include "output/file_output.h"
#include "util/queue.h"
#include "take/take.h"

namespace record {

class Writer {
  public:
    // `path` made new, a buffer of `buffer_bytes`; one channel for each
    // factor of `factors` (1: as it came), in the file's order; `failed`
    // set when a write fails. Throws when a factor is none the
    // interpolation makes (no file is made then) or the file cannot be
    // made.
    Writer(const std::string &path, size_t buffer_bytes, const std::vector<int> &factors,
           std::atomic<bool> *failed);
    ~Writer();

    // The next chunk of the file's channel `position`.
    void push(size_t position, Chunk chunk) { queue_.push(std::make_pair(position, std::move(chunk))); }
    void finish();                                    // the rest written, the file closed
    void remove();                                    // finished, its file deleted
    size_t channels() const { return channels_.size(); }
    uint64_t samples() const { return samples_; }     // each channel's in the file
    uint64_t bytes() const { return samples_ * 4 * channels_.size(); }
    const std::string &error() const { return output_.error(); }

  private:
    void run();
    void interleave();
    void heed_error();

    std::vector<Channel> channels_;                   // made before the file: a factor may be refused
    FileOutput output_;
    std::vector<std::vector<uint32_t> > pending_;     // each channel's samples not yet in the file
    std::vector<uint32_t> mixed_;
    Queue<std::pair<size_t, Chunk> > queue_;
    std::thread thread_;
    std::atomic<uint64_t> samples_;
    std::atomic<bool> *failed_;
    bool finished_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_OUTPUT_WRITER_H__ */
