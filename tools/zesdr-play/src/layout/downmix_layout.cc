/*
 * downmix_layout.cc: the downmixers' frames (type 4)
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

#include "layout/downmix_layout.h"

#include <cstring>

namespace record {

// A downmixer's bits in `settings`, and its code's among them.
const int kSettingMask = (1 << DMX_SETTING_BITS) - 1;
const int kCodeMask = (1 << DMX_CODE_BITS) - 1;

// Downmixer n's bits of `field`, and its decimation from them (0: off).
static int setting_of(uint16_t field, int n)
{
    return field >> (DMX_SETTING_BITS * n) & kSettingMask;
}

static int decimation_of(int setting)
{
    const int code = setting & kCodeMask;
    return code ? 1 << code : 0;
}

// A code the format has: DMX_CODE_MIN up to a frame's, whose decimation
// is DMX_FRAME_INSTANTS; 0 is off.
bool DownmixLayout::sound(uint16_t field)
{
    for (int n = 0; n < DMX_DOWNMIXERS; ++n) {
        const int code = setting_of(field, n) & kCodeMask;
        if (code && (code < DMX_CODE_MIN || 1 << code > DMX_FRAME_INSTANTS))
            return false;
    }
    return true;
}

DownmixLayout::DownmixLayout(uint16_t field) : field_(field), columns_(DMX_DOWNMIXERS)
{
    // Each downmixer's channel and decimation from its bits of the field.
    for (int n = 0; n < DMX_DOWNMIXERS; ++n) {
        const int setting = setting_of(field, n);
        channel_[n] = setting >> DMX_CODE_BITS;
        decimation_[n] = decimation_of(setting);
        if (decimation_[n])
            streams_.push_back(n);
    }
    // Instant by instant, the lowest downmixer first: every one whose
    // decimation divides the instant.
    for (int t = 0; t < DMX_FRAME_INSTANTS; ++t)
        for (int n = 0; n < DMX_DOWNMIXERS; ++n)
            if (decimation_[n] && t % decimation_[n] == 0) {
                columns_[n].push_back(order_.size());
                order_.push_back(n);
            }
}

std::string DownmixLayout::what(int n) const
{
    return "downmixer " + std::to_string(n) + " on rx" + std::to_string(channel_[n] + 1);
}

void DownmixLayout::extract(const uint8_t *payload, size_t units, int n, uint32_t *out) const
{
    const size_t frame_bytes = unit_bytes();
    for (size_t f = 0; f < units; ++f) {
        const uint8_t *frame = payload + f * frame_bytes;
        for (size_t c : columns_[n])
            memcpy(out++, frame + c * DMX_SAMPLE_SIZE, DMX_SAMPLE_SIZE);
    }
}

}  // namespace record
