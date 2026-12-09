/*
 * take.cc: the take: its layout, its counter, each stream's samples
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

#include "take/take.h"

#include <utility>

#include "util/config.h"

namespace record {

Take::Take(std::unique_ptr<Layout> layout, const Header &first, double rate)
    : layout_(std::move(layout)), units_(first.sets), packets_(0), lost_units_(0), ignored_(0)
{
    step_ = static_cast<uint64_t>(units_) * layout_->instants_per_unit();
    first_ = next_ = first.counter;
    max_gap_ = static_cast<uint64_t>(rate * kMaxGapSeconds);
}

bool Take::holds(const Layout &layout, const Header &header, size_t length)
{
    return length == header.size + static_cast<size_t>(header.sets) * layout.unit_bytes();
}

void Take::split(const Block &block, size_t from, const Emit &emit)
{
    const Layout &l = *layout_;
    for (size_t i = from; i < block.count && !ended(); ++i) {
        const uint8_t *p = block.slot(i);
        Header h;
        if (!Header::parse(p, block.lengths[i], &h) || h.type != l.type() || !h.sets) {
            ++ignored_;
            continue;
        }
        // Its settings, then its length against its units: a packet that
        // claims more units than it carries is ignored, never read.
        if (h.channels != l.field()) {
            ended_ = "the settings changed";
            break;
        }
        if (!holds(l, h, block.lengths[i])) {
            ++ignored_;
            continue;
        }

        // Its units the take's, so that extract() reads what it holds.
        if (h.sets != units_) {
            ended_ = "the settings changed";
            break;
        }
        if (h.counter != next_) {
            if (h.counter < next_) {
                ended_ = "the counter went back";
                break;
            }
            const uint64_t gap = h.counter - next_;
            if (gap % l.instants_per_unit() || gap > max_gap_) {
                ended_ = "the counter jumped";
                break;
            }
            const uint64_t units = gap / l.instants_per_unit();
            const Lost run = {(next_ - first_) / l.instants_per_unit(), units};
            lost_.push_back(run);
            lost_units_ += units;
            for (int n : l.streams()) {
                Chunk zeros;
                zeros.zeros = units * l.samples_per_unit(n);
                emit(n, std::move(zeros));
            }
        }
        ++packets_;
        for (int n : l.streams()) {
            Chunk chunk;
            chunk.samples.resize(static_cast<size_t>(units_) * l.samples_per_unit(n));
            l.extract(p + h.size, static_cast<size_t>(units_), n, &chunk.samples[0]);
            emit(n, std::move(chunk));
        }
        next_ = h.counter + step_;
    }
}

}  // namespace record
