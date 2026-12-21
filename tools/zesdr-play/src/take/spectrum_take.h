/*
 * spectrum_take.h: a take of spectra: each spectrum's blocks joined,
 * sequence followed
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
 * The first sound spectrum datagram fixes the take: its span (block_start,
 * block_count, block_size), fft_size, width, scale and shift, which every
 * record of the take has. split() joins the datagrams of one spectrum (one
 * sample_counter and band) into its record, of the format `spectra`
 * (tools/zesdr-play/format.py, through the generated spectra_format.h):
 * its head, then the span's bins, 16 bits each, an 8-bit bin widened as
 * the format `spectrum` defines it (its byte is bits 15 to 8 of the
 * value). A record
 * is handed on once every block is there; a spectrum still missing one
 * when the next begins is counted incomplete and not written. The one that
 * the take's end cuts off is not written either, and not counted: the take
 * was over before it was whole, which is no loss. Nor is a first one that
 * the take joined in the middle, unless a block sent after the take's first
 * datagram is missing. The header's sequence is followed: a gap counts its
 * datagrams lost, in the spectrum cut off too, the wrap at 2^32 none. A
 * datagram that no spectrum has, or of another type, is passed over and
 * counted; a sound one with other settings, the gap before it counted, or a
 * sequence behind the one expected, ends the take, what came before kept.
 */

#ifndef __ZESDR_PLAY_TAKE_SPECTRUM_TAKE_H__
#define __ZESDR_PLAY_TAKE_SPECTRUM_TAKE_H__

#include <cstdint>
#include <functional>
#include <string>
#include <vector>

#include "net/packet.h"
#include "net/receiver.h"

namespace record {

class SpectrumTake {
  public:
    // Fixed by its first datagram, with this header, which
    // SpectrumHeader::parse() has passed.
    explicit SpectrumTake(const SpectrumHeader &first);

    // The Block's datagrams from number `from` on (the take's first
    // datagram in its first Block, 0 after it): `emit` called with each
    // spectrum's record once the spectrum is whole.
    typedef std::function<void(std::vector<uint8_t> record)> Emit;
    void split(const Block &block, size_t from, const Emit &emit);

    const SpectrumHeader &settings() const { return first_; }   // fft_size, width, scale, shift, the span
    size_t bins() const { return static_cast<size_t>(first_.block_count) * first_.block_size; }
    size_t record_bytes() const;
    uint64_t packets() const { return packets_; }          // taken
    uint64_t lost() const { return lost_; }                // datagrams missing from sequence
    uint64_t incomplete() const { return incomplete_; }    // spectra a block of which was missing
    uint64_t ignored() const { return ignored_; }          // of another type, or no spectrum's
    bool ended() const { return !ended_.empty(); }
    const std::string &reason() const { return ended_; }

  private:
    bool same_settings(const SpectrumHeader &h) const;
    void begin(const SpectrumHeader &h);
    void place(const SpectrumHeader &h, const uint8_t *bins);

    SpectrumHeader first_;
    uint32_t next_sequence_;
    uint64_t packets_, lost_, incomplete_, ignored_;
    std::string ended_;

    // The spectrum in assembly: its name, its record, its blocks there.
    bool assembling_;
    uint64_t counter_;
    uint8_t band_;
    std::vector<uint8_t> record_;
    std::vector<bool> have_;
    size_t blocks_there_;
    size_t blocks_due_;    // those the take could receive: fewer in a first one joined in the middle
};

}  // namespace record

#endif /* __ZESDR_PLAY_TAKE_SPECTRUM_TAKE_H__ */
