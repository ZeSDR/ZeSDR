/*
 * interpolator.cc: a stream brought to a higher rate in 16-bit fixed point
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

#include "output/interpolator.h"

#include <cstring>
#include <stdexcept>

namespace record {

// The R outputs between x[i] and x[i+1] for each i < n, x interleaved I
// and Q: R and its log2 constants, so the loops unroll and vectorise.
template <int R, int SHIFT> static void lerp(const int16_t *x, size_t n, int16_t *y)
{
    for (size_t i = 0; i < n; ++i) {
        const int32_t i0 = x[2 * i], q0 = x[2 * i + 1];
        const int32_t i1 = x[2 * i + 2], q1 = x[2 * i + 3];
        int16_t *o = y + 2 * R * i;
        for (int k = 0; k < R; ++k) {
            o[2 * k] = static_cast<int16_t>((i0 * (R - k) + i1 * k + R / 2) >> SHIFT);
            o[2 * k + 1] = static_cast<int16_t>((q0 * (R - k) + q1 * k + R / 2) >> SHIFT);
        }
    }
}

Interpolator::Interpolator(int factor) : factor_(factor), started_(false), last_(0)
{
    if (factor != 2 && factor != 4 && factor != 8)
        throw std::invalid_argument("an interpolation factor of 2, 4 or 8");
}

void Interpolator::run(const uint32_t *in, size_t n, std::vector<uint32_t> *out)
{
    if (!n)
        return;
    if (!started_) {                // the first sample's outputs need the second
        started_ = true;
        last_ = in[0];
        ++in;
        --n;
    }
    if (!n)
        return;
    pairs_.resize(2 * (n + 1));
    memcpy(&pairs_[0], &last_, sizeof last_);
    memcpy(&pairs_[2], in, n * sizeof *in);
    const size_t at = out->size();
    out->resize(at + n * factor_);
    int16_t *y = reinterpret_cast<int16_t *>(&(*out)[at]);
    switch (factor_) {
    case 2: lerp<2, 1>(&pairs_[0], n, y); break;
    case 4: lerp<4, 2>(&pairs_[0], n, y); break;
    default: lerp<8, 3>(&pairs_[0], n, y); break;
    }
    last_ = in[n - 1];
}

void Interpolator::flush(std::vector<uint32_t> *out)
{
    if (!started_)
        return;
    const uint32_t zero = 0;
    run(&zero, 1, out);
    started_ = false;
}

}  // namespace record
