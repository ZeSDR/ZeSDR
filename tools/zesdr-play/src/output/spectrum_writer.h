/*
 * spectrum_writer.h: the spectra's file, written in a thread of its own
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
 * The take's records, each whole and of one size, written in the order
 * they come through a buffer of its own (file_output.h), so that the
 * splitting never waits for the disk. A write that fails ends the file
 * there: the flag the writer was given is raised, which ends the take, and
 * records() is the whole records the file holds.
 */

#ifndef __ZESDR_PLAY_OUTPUT_SPECTRUM_WRITER_H__
#define __ZESDR_PLAY_OUTPUT_SPECTRUM_WRITER_H__

#include <atomic>
#include <cstdint>
#include <string>
#include <thread>
#include <vector>

#include "output/file_output.h"
#include "util/queue.h"

namespace record {

class SpectrumWriter {
  public:
    // `path` made new, a buffer of `buffer_bytes`, records of
    // `record_bytes`; `failed` set when a write fails. Throws when the file
    // cannot be made.
    SpectrumWriter(const std::string &path, size_t buffer_bytes, size_t record_bytes, std::atomic<bool> *failed);
    ~SpectrumWriter();

    // The next record, of record_bytes: never empty, which ends the queue.
    void push(std::vector<uint8_t> record) { queue_.push(std::move(record)); }
    void finish();                                      // the rest written, the file closed
    void remove();                                      // finished, its file deleted
    uint64_t records() const { return records_; }       // whole in the file
    uint64_t bytes() const { return records_ * record_bytes_; }
    const std::string &error() const { return output_.error(); }

  private:
    void run();
    void heed_error();

    FileOutput output_;
    size_t record_bytes_;
    Queue<std::vector<uint8_t> > queue_;
    std::thread thread_;
    std::atomic<uint64_t> records_;
    std::atomic<bool> *failed_;
    bool finished_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_OUTPUT_SPECTRUM_WRITER_H__ */
