/*
 * layout.h: what a packet carries: its streams and where their samples are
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
 * The recorder's view of a packet's payload, whichever the source: a list of
 * streams (the downmixers in use, or the plain stream's channels), each with
 * a name for its file, its receive channel and its decimation (input
 * instants a sample); the payload as units (a downmixer frame of 32
 * instants, or a plain set of one) of fixed size; and extract(), each
 * stream's samples of a run of units as 16-bit I and Q packed in a
 * uint32_t, the same in both sources. make() picks the layout from a packet's
 * header: DownmixLayout (downmix_layout.h) or StreamLayout (stream_layout.h).
 */

#ifndef __ZESDR_PLAY_LAYOUT_LAYOUT_H__
#define __ZESDR_PLAY_LAYOUT_LAYOUT_H__

#include <cstddef>
#include <cstdint>
#include <memory>
#include <string>
#include <vector>

#include "net/packet.h"

namespace record {

class Layout {
  public:
    virtual ~Layout() {}

    // The layout of the packet with this header; none (nullptr) for one
    // that carries no samples (metadata, the header alone) and for one
    // whose field no take can have: no stream in it, or settings its
    // format does not have. What comes from the network is checked here,
    // before a take is made of it.
    static std::unique_ptr<Layout> make(const Header &header);

    // Every name a stream's file can have, whichever the source: "rx1"
    // and "rx2" (IQ_CHANNELS_MAX of them), "0" to "3" (DMX_DOWNMIXERS).
    static std::vector<std::string> names();

    virtual const char *source() const = 0;                 // "downmix" or "stream"
    virtual int type() const = 0;                           // the packets' type (packet_types.h)
    virtual uint16_t field() const = 0;                     // the header's channels or settings
    virtual std::string name(int stream) const = 0;         // in the file's name: "0" to "3", "rx1", "rx2"
    virtual std::string what(int stream) const = 0;         // for people: "downmixer 0 on rx1", "rx2"
    virtual int channel(int stream) const = 0;              // 0: RX1, 1: RX2
    virtual int decimation(int stream) const = 0;           // input instants a sample
    virtual uint64_t instants_per_unit() const = 0;
    virtual size_t unit_bytes() const = 0;
    virtual size_t samples_per_unit(int stream) const = 0;

    // Stream `stream`'s samples of `units` units at `payload`, into `out`.
    virtual void extract(const uint8_t *payload, size_t units, int stream, uint32_t *out) const = 0;

    const std::vector<int> &streams() const { return streams_; }  // in their order
    int smallest_decimation() const;

  protected:
    std::vector<int> streams_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_LAYOUT_LAYOUT_H__ */
