/*
 * stream_layout.h: the plain IQ stream's sample sets (type 1)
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
 * The plain stream of the AD9361's channels, as slot 1 sends them: the
 * header's `channels` a mask (bit 0 RX1, bit 1 RX2: IQ_CHANNELS_MAX
 * channels), a set one input instant with each channel's sample, the
 * lowest channel first: I and Q, 12 bits each, two's
 * complement, in IQ_SAMPLE_SIZE bytes, taken apart by the generated
 * iq_sample_unpack() (iq_format.h).
 * extract() widens each to 16 bits on the downmixers' scale (kStreamShift:
 * their output step is an eighth of the ADC's least significant bit,
 * REQ-DMX-001), so the same signal has the same numbers in both sources.
 */

#ifndef __ZESDR_PLAY_LAYOUT_STREAM_LAYOUT_H__
#define __ZESDR_PLAY_LAYOUT_STREAM_LAYOUT_H__

#include "layout/layout.h"

namespace record {

const int kStreamShift = 3;             // x 8: the downmixers' scale

class StreamLayout : public Layout {
  public:
    // The layout of `mask`, which sound() has passed.
    explicit StreamLayout(uint16_t mask);

    // Whether `mask` names no channel beyond the format's.
    static bool sound(uint16_t mask) { return !(mask >> IQ_CHANNELS_MAX); }

    static std::string name_of(int n) { return "rx" + std::to_string(n + 1); }

    const char *source() const override { return "stream"; }
    int type() const override { return PACKET_TYPE_IQ_SAMPLES; }
    uint16_t field() const override { return mask_; }
    std::string name(int n) const override { return name_of(n); }
    std::string what(int n) const override { return name(n); }
    int channel(int n) const override { return n; }
    int decimation(int) const override { return 1; }
    uint64_t instants_per_unit() const override { return 1; }
    size_t unit_bytes() const override { return streams_.size() * IQ_SAMPLE_SIZE; }
    size_t samples_per_unit(int) const override { return 1; }
    void extract(const uint8_t *payload, size_t units, int n, uint32_t *out) const override;

  private:
    uint16_t mask_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_LAYOUT_STREAM_LAYOUT_H__ */
