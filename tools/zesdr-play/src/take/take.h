/*
 * take.h: the take: its layout, its counter, each stream's samples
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
 * The first packet that carries samples fixes the take: its type, its
 * layout (layout.h) and its length. split() turns a Block of datagrams into
 * each stream's samples, in order: the counter followed, the units (frames
 * or sets) of lost packets as runs of zeros, so that a stream's sample i is
 * at input instant first_counter + i x its decimation. Packets of another
 * type are ignored and counted, ones with the header alone too, and ones
 * whose length is not their header and their units, which are never read
 * (the packets before the take's first are the Recorder's to count);
 * other settings or another number of units, a counter going back or a
 * jump of more than kMaxGapSeconds end the take, what came before kept.
 */

#ifndef __ZESDR_PLAY_TAKE_TAKE_H__
#define __ZESDR_PLAY_TAKE_TAKE_H__

#include <cstdint>
#include <functional>
#include <memory>
#include <string>
#include <vector>

#include "layout/layout.h"
#include "net/receiver.h"

namespace record {

// A stream's next part: samples, or a run of zeros.
struct Chunk {
    std::vector<uint32_t> samples;
    uint64_t zeros;

    Chunk() : zeros(0) {}
};

class Take {
  public:
    // Fixed by its first packet, with this header and layout, which the
    // caller has checked with holds(); `rate` the input instants a second,
    // for the longest gap.
    Take(std::unique_ptr<Layout> layout, const Header &first, double rate);

    // Whether a datagram of `length` bytes with this header and layout
    // holds its header and its `sets` units exactly: a packet that claims
    // more than it carries is never read.
    static bool holds(const Layout &layout, const Header &header, size_t length);

    // The Block's datagrams from number `from` on (the take's first
    // packet in its first Block, 0 after it): `emit` called with each
    // stream's chunks in order.
    typedef std::function<void(int stream, Chunk chunk)> Emit;
    void split(const Block &block, size_t from, const Emit &emit);

    const Layout &layout() const { return *layout_; }
    uint64_t first_counter() const { return first_; }
    int units() const { return units_; }                   // frames or sets in a packet
    uint64_t packets() const { return packets_; }          // taken
    uint64_t lost_units() const { return lost_units_; }
    uint64_t lost_packets() const { return units_ ? lost_units_ / units_ : 0; }
    uint64_t ignored() const { return ignored_; }          // of another type, or the header alone
    bool ended() const { return !ended_.empty(); }
    const std::string &reason() const { return ended_; }

    // A run of lost units: where it starts among the take's units, and how
    // many.
    struct Lost {
        uint64_t first_unit, units;
    };
    const std::vector<Lost> &lost() const { return lost_; }

  private:
    std::unique_ptr<Layout> layout_;
    int units_;
    uint64_t step_;                 // input instants a packet
    uint64_t first_, next_;
    uint64_t max_gap_;
    uint64_t packets_, lost_units_, ignored_;
    std::string ended_;
    std::vector<Lost> lost_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_TAKE_TAKE_H__ */
