/*
 * channel.cc: one stream on its way to its file: zeros and the common rate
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

#include "output/channel.h"

#include <algorithm>

#include "util/config.h"

namespace record {

Channel::Channel(int factor)
{
    if (factor > 1)
        interpolate_.reset(new Interpolator(factor));
}

void Channel::put(const uint32_t *samples, size_t n, std::vector<uint32_t> *out)
{
    if (interpolate_)
        interpolate_->run(samples, n, out);
    else
        out->insert(out->end(), samples, samples + n);
}

void Channel::take(const Chunk &chunk, std::vector<uint32_t> *out)
{
    static const std::vector<uint32_t> zeros(kZeroSamples, 0);
    for (uint64_t left = chunk.zeros; left;) {
        const size_t n = static_cast<size_t>(std::min<uint64_t>(left, zeros.size()));
        put(&zeros[0], n, out);
        left -= n;
    }
    if (!chunk.samples.empty())
        put(&chunk.samples[0], chunk.samples.size(), out);
}

void Channel::finish(std::vector<uint32_t> *out)
{
    if (interpolate_)
        interpolate_->flush(out);
}

}  // namespace record
