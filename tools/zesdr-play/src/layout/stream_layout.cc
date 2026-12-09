/*
 * stream_layout.cc: the plain IQ stream's sample sets (type 1)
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

#include "layout/stream_layout.h"

namespace record {

StreamLayout::StreamLayout(uint16_t mask) : mask_(mask)
{
    for (int n = 0; n < IQ_CHANNELS_MAX; ++n)
        if (mask_ >> n & 1)
            streams_.push_back(n);
}

// A sample's part, sign-extended by iq_sample_unpack(), on the downmixers'
// scale.
static int32_t widen(int16_t part)
{
    return part * (1 << kStreamShift);
}

void StreamLayout::extract(const uint8_t *payload, size_t units, int n, uint32_t *out) const
{
    const size_t set_bytes = unit_bytes();
    // The channel's place in a set: behind the lower channels in it.
    size_t at = 0;
    for (int lower : streams_)
        if (lower < n)
            at += IQ_SAMPLE_SIZE;
    for (size_t s = 0; s < units; ++s) {
        int16_t sample_i, sample_q;
        iq_sample_unpack(payload + s * set_bytes + at, &sample_i, &sample_q);
        const uint16_t i = static_cast<uint16_t>(widen(sample_i));
        const uint16_t q = static_cast<uint16_t>(widen(sample_q));
        out[s] = i | static_cast<uint32_t>(q) << 16;
    }
}

}  // namespace record
