/*
 * downmix_layout.h: the downmixers' frames (type 4)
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
 * The DMX_DOWNMIXERS downmixers' settings, as a header's `settings`
 * carries them: for downmixer n its DMX_SETTING_BITS bits from bit
 * DMX_SETTING_BITS x n, the lowest DMX_CODE_BITS of them log2 of its
 * decimation (0: off), the bit above its channel. A frame is
 * DMX_FRAME_INSTANTS input instants: in each instant that is a multiple of
 * a downmixer's decimation that downmixer's sample, the lowest downmixer
 * first, DMX_SAMPLE_SIZE bytes a sample (16-bit I and Q, little-endian), as
 * the file has them. The constants are the generated dmx_format.h's.
 */

#ifndef __ZESDR_PLAY_LAYOUT_DOWNMIX_LAYOUT_H__
#define __ZESDR_PLAY_LAYOUT_DOWNMIX_LAYOUT_H__

#include "layout/layout.h"

namespace record {

class DownmixLayout : public Layout {
  public:
    // The layout of `field`, which sound() has passed.
    explicit DownmixLayout(uint16_t field);

    // Whether every downmixer of `field` is off or has a code the format
    // has: DMX_CODE_MIN to log2 of DMX_FRAME_INSTANTS, 2 to 5. A field
    // with another comes from no downmixer.
    static bool sound(uint16_t field);

    static std::string name_of(int n) { return std::to_string(n); }

    const char *source() const override { return "downmix"; }
    int type() const override { return PACKET_TYPE_DMX_FRAMES; }
    uint16_t field() const override { return field_; }
    std::string name(int n) const override { return name_of(n); }
    std::string what(int n) const override;
    int channel(int n) const override { return channel_[n]; }
    int decimation(int n) const override { return decimation_[n]; }
    uint64_t instants_per_unit() const override { return DMX_FRAME_INSTANTS; }
    size_t unit_bytes() const override { return order_.size() * DMX_SAMPLE_SIZE; }
    size_t samples_per_unit(int n) const override { return columns_[n].size(); }
    void extract(const uint8_t *payload, size_t units, int n, uint32_t *out) const override;

  private:
    uint16_t field_;
    int channel_[DMX_DOWNMIXERS];
    int decimation_[DMX_DOWNMIXERS];
    std::vector<int> order_;                            // the downmixer of each sample of a frame
    std::vector<std::vector<size_t> > columns_;         // each downmixer's places in a frame
};

}  // namespace record

#endif /* __ZESDR_PLAY_LAYOUT_DOWNMIX_LAYOUT_H__ */
