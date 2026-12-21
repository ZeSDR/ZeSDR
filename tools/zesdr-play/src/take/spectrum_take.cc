/*
 * spectrum_take.cc: the spectra's blocks joined into records, sequence
 * followed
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

#include "take/spectrum_take.h"

#include <utility>

#include "spectra_format.h"

namespace record {

// A sequence this far ahead of the one expected, or farther, modulo 2^32,
// is behind it: half the field's range.
const uint32_t kSequenceBehind = uint32_t(1) << (SPECTRUM_SEQUENCE_BITS - 1);

// An 8-bit bin is bits 15 to 8 of its value: its weight in the record's
// 16-bit bin.
const int kNarrowShift = SPECTRUM_BIN16_VALUE_BITS - SPECTRUM_BIN8_VALUE_BITS;

SpectrumTake::SpectrumTake(const SpectrumHeader &first)
    : first_(first), next_sequence_(first.sequence), packets_(0), lost_(0), incomplete_(0), ignored_(0),
      assembling_(false), counter_(0), band_(0), blocks_there_(0), blocks_due_(0)
{
}

size_t SpectrumTake::record_bytes() const { return SPECTRA_HEADER_SIZE + bins() * SPECTRA_BIN_SIZE; }

// The settings every record of the take has.
bool SpectrumTake::same_settings(const SpectrumHeader &h) const
{
    return h.fft_size == first_.fft_size && h.width == first_.width && h.scale == first_.scale &&
           h.shift == first_.shift && h.block_start == first_.block_start && h.block_count == first_.block_count &&
           h.block_size == first_.block_size;
}

// The next spectrum in assembly, `h`'s: the one before, missing a block
// that was due, counted incomplete; the new one's head written (its
// reserved bytes 0), its bins zero. A spectrum's blocks come in order: in
// the take's first, those before its first datagram's are not due. They
// were sent before the take; one lost at its very start looks the same.
void SpectrumTake::begin(const SpectrumHeader &h)
{
    if (assembling_ && blocks_there_ < blocks_due_)
        ++incomplete_;
    assembling_ = true;
    counter_ = h.sample_counter;
    band_ = h.band;
    record_.assign(record_bytes(), 0);
    uint8_t *head = &record_[0];
    spectra_set_sample_counter(head, h.sample_counter);
    spectra_set_band(head, h.band);
    spectra_set_fft_size(head, h.fft_size);
    spectra_set_width(head, h.width);
    spectra_set_scale(head, h.scale);
    spectra_set_shift(head, h.shift);
    have_.assign(first_.block_count, false);
    blocks_there_ = 0;
    blocks_due_ = first_.block_count - (packets_ == 1 ? h.block_index : 0);
}

// Block `h.block_index`'s bins at `bins` into the record, at its place
// among the span's, each as a 16-bit value (a block that comes again is
// written again, and counted once).
void SpectrumTake::place(const SpectrumHeader &h, const uint8_t *bins)
{
    uint8_t *out = &record_[SPECTRA_HEADER_SIZE + static_cast<size_t>(h.block_index) * h.block_size * SPECTRA_BIN_SIZE];
    for (size_t b = 0; b < h.block_size; ++b) {
        uint16_t value;
        if (h.width == SPECTRUM_WIDTH_BITS16) {
            spectrum_bin16_unpack(bins + b * SPECTRUM_BIN16_SIZE, &value);
        } else {
            uint8_t narrow;
            spectrum_bin8_unpack(bins + b * SPECTRUM_BIN8_SIZE, &narrow);
            value = static_cast<uint16_t>(narrow << kNarrowShift);
        }
        spectra_bin_pack(out + b * SPECTRA_BIN_SIZE, value);
    }
    if (!have_[h.block_index]) {
        have_[h.block_index] = true;
        ++blocks_there_;
    }
}

void SpectrumTake::split(const Block &block, size_t from, const Emit &emit)
{
    for (size_t i = from; i < block.count && !ended(); ++i) {
        // A datagram that no spectrum has, or of another type: passed
        // over, counted, never read further.
        const uint8_t *p = block.slot(i);
        SpectrumHeader h;
        if (!SpectrumHeader::parse(p, block.lengths[i], &h)) {
            ++ignored_;
            continue;
        }

        // The engine's count of its datagrams, whatever their settings: a
        // gap is datagrams lost, the wrap at 2^32 none (unsigned
        // arithmetic), one behind the expected the engine's restart, no
        // gap. Then the take's settings.
        const uint32_t gap = h.sequence - next_sequence_;
        const bool behind = gap >= kSequenceBehind;
        if (!behind)
            lost_ += gap;
        if (!same_settings(h)) {
            ended_ = "the spectra's settings changed";
            break;
        }
        if (behind) {
            ended_ = "the sequence went back";
            break;
        }
        next_sequence_ = h.sequence + 1;
        ++packets_;

        // Its spectrum, the one in assembly or the next; out once whole.
        if (!assembling_ || h.sample_counter != counter_ || h.band != band_)
            begin(h);
        place(h, p + SPECTRUM_HEADER_SIZE);
        if (blocks_there_ == first_.block_count) {
            emit(std::move(record_));
            assembling_ = false;
        }
    }
}

}  // namespace record
