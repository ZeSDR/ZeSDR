/*
 * spectrum_writer.cc: the spectra's records into their file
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

#include "output/spectrum_writer.h"

#include <utility>

namespace record {

SpectrumWriter::SpectrumWriter(const std::string &path, size_t buffer_bytes, size_t record_bytes,
                               std::atomic<bool> *failed)
    : output_(path, buffer_bytes), record_bytes_(record_bytes), records_(0), failed_(failed), finished_(false)
{
    try {
        thread_ = std::thread(&SpectrumWriter::run, this);
    } catch (...) {
        output_.remove();           // no thread: no file left behind
        throw;
    }
}

SpectrumWriter::~SpectrumWriter() { finish(); }

void SpectrumWriter::finish()
{
    if (finished_)
        return;
    finished_ = true;
    queue_.push(std::vector<uint8_t>());            // the end of the queue
    thread_.join();
    output_.close();
    heed_error();
}

void SpectrumWriter::remove()
{
    finish();
    output_.remove();
}

// After a write that failed: the whole records the file holds, and the
// take told to end.
void SpectrumWriter::heed_error()
{
    if (output_.error().empty())
        return;
    records_ = output_.written() / record_bytes_;
    *failed_ = true;
}

void SpectrumWriter::run()
{
    for (;;) {
        std::vector<uint8_t> record = queue_.pop();
        if (record.empty())
            break;
        if (!output_.error().empty())
            continue;               // the file has ended: the rest is dropped
        output_.write(record.data(), record.size());
        ++records_;
        heed_error();
    }
}

}  // namespace record
