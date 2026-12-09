/*
 * writer.cc: one file, of one stream or several interleaved, in a thread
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
 */

#include "output/writer.h"

#include <algorithm>

namespace record {

static const size_t kEnd = SIZE_MAX;            // a position: the end of the queue

static std::vector<Channel> channels_of(const std::vector<int> &factors)
{
    std::vector<Channel> channels;
    for (int f : factors)
        channels.push_back(Channel(f));
    return channels;
}

Writer::Writer(const std::string &path, size_t buffer_bytes, const std::vector<int> &factors,
               std::atomic<bool> *failed)
    : channels_(channels_of(factors)), output_(path, buffer_bytes), pending_(factors.size()), samples_(0),
      failed_(failed), finished_(false)
{
    try {
        thread_ = std::thread(&Writer::run, this);
    } catch (...) {
        output_.remove();           // no thread: no file left behind
        throw;
    }
}

Writer::~Writer() { finish(); }

void Writer::finish()
{
    if (finished_)
        return;
    finished_ = true;
    queue_.push(std::make_pair(kEnd, Chunk()));
    thread_.join();
    output_.close();
    heed_error();
}

void Writer::remove()
{
    finish();
    output_.remove();
}

// After a write that failed: the samples the file holds, and the take
// told to end.
void Writer::heed_error()
{
    if (output_.error().empty())
        return;
    samples_ = output_.written() / (sizeof(uint32_t) * channels_.size());
    *failed_ = true;
}

void Writer::run()
{
    for (;;) {
        std::pair<size_t, Chunk> item = queue_.pop();
        if (item.first == kEnd)
            break;
        if (!output_.error().empty())
            continue;               // the file has ended: the rest is dropped
        channels_[item.first].take(item.second, &pending_[item.first]);
        interleave();
    }
    for (size_t p = 0; p < channels_.size(); ++p)
        channels_[p].finish(&pending_[p]);
    interleave();
}

// What every channel has, to the file: as it is for one channel, sample by
// sample in turn for several.
void Writer::interleave()
{
    size_t n = pending_[0].size();
    for (const std::vector<uint32_t> &p : pending_)
        n = std::min(n, p.size());
    if (!n)
        return;
    if (pending_.size() == 1) {
        output_.write(&pending_[0][0], n * sizeof(uint32_t));
    } else {
        const size_t k = pending_.size();
        mixed_.resize(n * k);
        for (size_t c = 0; c < k; ++c)
            for (size_t i = 0; i < n; ++i)
                mixed_[i * k + c] = pending_[c][i];
        output_.write(&mixed_[0], mixed_.size() * sizeof(uint32_t));
    }
    for (std::vector<uint32_t> &p : pending_)
        p.erase(p.begin(), p.begin() + static_cast<std::ptrdiff_t>(n));
    samples_ += n;
    heed_error();
}

}  // namespace record
