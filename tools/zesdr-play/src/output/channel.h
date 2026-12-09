/*
 * channel.h: one stream on its way to its file: zeros and the common rate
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
 * A stream's chunks (take.h) as the samples its file holds: a run of lost
 * units as zeros, the samples as they came; with a factor above 1 all of it
 * interpolated to that many times the rate (interpolator.h), so that the
 * zeros keep their place in time too.
 */

#ifndef __ZESDR_PLAY_OUTPUT_CHANNEL_H__
#define __ZESDR_PLAY_OUTPUT_CHANNEL_H__

#include <cstdint>
#include <memory>
#include <vector>

#include "output/interpolator.h"
#include "take/take.h"

namespace record {

class Channel {
  public:
    explicit Channel(int factor);       // 1: as it came

    // Appends to `out` the samples `chunk` completes.
    void take(const Chunk &chunk, std::vector<uint32_t> *out);

    // Appends the last samples the interpolator held back.
    void finish(std::vector<uint32_t> *out);

  private:
    void put(const uint32_t *samples, size_t n, std::vector<uint32_t> *out);

    std::unique_ptr<Interpolator> interpolate_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_OUTPUT_CHANNEL_H__ */
