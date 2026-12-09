/*
 * layout.cc: what a packet carries: its streams and where their samples are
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

#include "layout/layout.h"

#include "layout/downmix_layout.h"
#include "layout/stream_layout.h"

namespace record {

std::unique_ptr<Layout> Layout::make(const Header &header)
{
    if (!header.sets)
        return std::unique_ptr<Layout>();
    std::unique_ptr<Layout> layout;
    if (header.type == PACKET_TYPE_DMX_FRAMES && DownmixLayout::sound(header.channels))
        layout.reset(new DownmixLayout(header.channels));
    else if (header.type == PACKET_TYPE_IQ_SAMPLES && StreamLayout::sound(header.channels))
        layout.reset(new StreamLayout(header.channels));
    if (layout && layout->streams().empty())
        layout.reset();
    return layout;
}

std::vector<std::string> Layout::names()
{
    std::vector<std::string> all;
    for (int n = 0; n < IQ_CHANNELS_MAX; ++n)
        all.push_back(StreamLayout::name_of(n));
    for (int n = 0; n < DMX_DOWNMIXERS; ++n)
        all.push_back(DownmixLayout::name_of(n));
    return all;
}

int Layout::smallest_decimation() const
{
    int smallest = 0;
    for (int n : streams_)
        if (!smallest || decimation(n) < smallest)
            smallest = decimation(n);
    return smallest;
}

}  // namespace record
