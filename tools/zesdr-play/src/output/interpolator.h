/*
 * interpolator.h: a stream brought to a higher rate in 16-bit fixed point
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
 * For `common_rate`: a stream `factor` times faster (2, 4 or 8), by a CIC
 * interpolator of two stages, each sample repeated `factor` times and
 * averaged over as many. Two boxcars are linear interpolation, so it is
 * computed as that, in integers: output factor x i + k is
 * (x[i] (factor - k) + x[i+1] k + factor/2) >> log2(factor), the boxcars'
 * value rounded. Each input sample comes out unchanged at every factor-th
 * place. The response is linear in phase; its delay of factor - 1 outputs is
 * dropped, so no phase changes and no delay. Its magnitude is sinc squared,
 * for signal and noise alike: 0.3 dB down at a tenth of the input rate,
 * 1.8 dB at a quarter, 7.8 dB at half. Samples are 16-bit I and Q packed in
 * a uint32_t, in and out; the loops vectorise.
 */

#ifndef __ZESDR_PLAY_OUTPUT_INTERPOLATOR_H__
#define __ZESDR_PLAY_OUTPUT_INTERPOLATOR_H__

#include <cstddef>
#include <cstdint>
#include <vector>

namespace record {

class Interpolator {
  public:
    explicit Interpolator(int factor);       // 2, 4 or 8

    // Appends to `out` the outputs that `n` more inputs complete.
    void run(const uint32_t *in, size_t n, std::vector<uint32_t> *out);

    // Appends the last `factor` outputs, which the next input would have
    // completed: towards zero, as after the stream's end.
    void flush(std::vector<uint32_t> *out);

  private:
    int factor_;
    bool started_;
    uint32_t last_;                 // the input whose outputs are still owed
    std::vector<int16_t> pairs_;    // last_ then the new inputs, I and Q
};

}  // namespace record

#endif /* __ZESDR_PLAY_OUTPUT_INTERPOLATOR_H__ */
