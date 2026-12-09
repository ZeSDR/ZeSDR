/*
 * packet.cc: a packet's header read by its type, through the generated
 * headers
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

#include "net/packet.h"

#include "util/common.h"

namespace record {

// Sets a packet at most: its field's width.
const size_t kIqSetsMax = (size_t(1) << IQ_SETS_BITS) - 1;

// The fields of the IQ stream's header at `p`, of IQ_HEADER_SIZE bytes.
static void parse_iq(const uint8_t *p, Header *header)
{
    header->type = iq_get_type(p);
    header->sets = iq_get_sets(p);
    header->channels = iq_get_channels(p);
    header->free_kb = iq_get_free_kb(p);
    header->counter = iq_get_counter(p);
    header->size = IQ_HEADER_SIZE;
}

// The fields of the downmixers' header at `p`, of DMX_HEADER_SIZE bytes.
static void parse_dmx(const uint8_t *p, Header *header)
{
    header->type = dmx_get_type(p);
    header->sets = dmx_get_frames(p);
    header->channels = dmx_get_settings(p);
    header->free_kb = 0;
    header->counter = dmx_get_counter(p);
    header->size = DMX_HEADER_SIZE;
}

bool Header::parse(const uint8_t *p, size_t length, Header *header)
{
    // The type first, from the first bytes, which every format has: as
    // many as packet_type() reads.
    if (length < sizeof(packet_type(p)))
        return false;
    switch (packet_type(p)) {

    // Each format's header once its bytes are there.
    case PACKET_TYPE_IQ_SAMPLES:
    case PACKET_TYPE_IQ_RECORDS:
        if (length < IQ_HEADER_SIZE)
            return false;
        parse_iq(p, header);
        return true;
    case PACKET_TYPE_DMX_FRAMES:
        if (length < DMX_HEADER_SIZE)
            return false;
        parse_dmx(p, header);
        return true;

    // Any other type.
    default:
        return false;
    }
}

// A block_count is a byte: every value of it is within the format's most.
static_assert(SPECTRUM_BLOCK_COUNT_MAX == UINT8_MAX, "a spectrum's blocks: a byte's values");

bool SpectrumHeader::parse(const uint8_t *p, size_t length, SpectrumHeader *header)
{
    // The type, once the header's bytes are there; then its fields.
    if (length < SPECTRUM_HEADER_SIZE || spectrum_get_type(p) != PACKET_TYPE_SPECTRUM_BLOCK)
        return false;
    SpectrumHeader &h = *header;
    h.sample_counter = spectrum_get_sample_counter(p);
    h.sequence = spectrum_get_sequence(p);
    h.block_start = spectrum_get_block_start(p);
    h.block_size = spectrum_get_block_size(p);
    h.block_index = spectrum_get_block_index(p);
    h.block_count = spectrum_get_block_count(p);
    h.band = spectrum_get_band(p);
    h.fft_size = spectrum_get_fft_size(p);
    h.width = spectrum_get_width(p);
    h.scale = spectrum_get_scale(p);
    h.shift = spectrum_get_shift(p);

    // Every code one the format has.
    if (h.width != SPECTRUM_WIDTH_BITS8 && h.width != SPECTRUM_WIDTH_BITS16)
        return false;
    if (h.scale != SPECTRUM_SCALE_LOG2 && h.scale != SPECTRUM_SCALE_LINEAR)
        return false;
    if (h.shift > SPECTRUM_SHIFT_MAX || h.fft_size > SPECTRUM_FFT_SIZE_MAX)
        return false;

    // The blocks: at least one, this one among them, each of a bin at
    // least, all within the spectrum's bins (in 64 bits: no sum wraps).
    if (!h.block_count || h.block_index >= h.block_count || !h.block_size)
        return false;
    const uint64_t end = h.block_start + static_cast<uint64_t>(h.block_count) * h.block_size;
    if (end > uint64_t(1) << h.fft_size)
        return false;

    // The length: the header and this block's bins, nothing more or less.
    return length == SPECTRUM_HEADER_SIZE + static_cast<size_t>(h.block_size) * h.bin_bytes();
}

size_t iq_sets_in(size_t sdr_mtu, unsigned mask)
{
    const size_t overhead = kIpv4Header + kUdpHeader + IQ_HEADER_SIZE;
    const size_t set = IQ_SAMPLE_SIZE * static_cast<size_t>(__builtin_popcount(mask));
    if (!set || sdr_mtu <= overhead)
        return 0;
    const size_t sets = (sdr_mtu - overhead) / set;
    return sets > kIqSetsMax ? 0 : sets;
}

}  // namespace record
