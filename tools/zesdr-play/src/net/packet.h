/*
 * packet.h: the header of a packet of the IQ stream, the downmixers or the
 * spectrum engine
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
 * A packet of the IQ stream, the downmixers or the spectrum engine, told
 * apart by its type (packet_types.h): type 1 the plain stream's sample sets
 * (slot 1), type 2 its metadata, which the recorder passes over, type 3 a
 * block of a spectrum's bins (slot 3), type 4 the downmixers' frames
 * (slot 2). The header's fields are read through the functions of the
 * generated iq_format.h, dmx_format.h and spectrum_format.h, which `make`
 * writes from the gateware's descriptions (bitqan/iqstream/format.py,
 * bitqan/downmix/format.py and bitqan/spectrum_engine/format.py): every
 * number little-endian (FMT-001, ARCH-041).
 * Header carries the samples' packets; SpectrumHeader the spectra's, each
 * checked against its format and its datagram's length as it is read.
 */

#ifndef __ZESDR_PLAY_NET_PACKET_H__
#define __ZESDR_PLAY_NET_PACKET_H__

#include <cstddef>
#include <cstdint>

#include "dmx_format.h"
#include "iq_format.h"
#include "packet_types.h"
#include "spectrum_format.h"

namespace record {

// A packet's header, its fields in host order, whichever its format.
struct Header {
    uint16_t type;              // PACKET_TYPE_IQ_SAMPLES, _IQ_RECORDS or _DMX_FRAMES
    uint16_t sets;              // iq's sets or dmx's frames in the packet; 0: the header alone
    uint16_t channels;          // iq's mask of channels or dmx's settings of the downmixers
    uint16_t free_kb;           // iq's announced space in IQ_FREE_UNIT bytes (REQ-IQ-006); dmx's: 0
    uint64_t counter;           // the input instant of the first set or frame
    size_t size;                // the header's bytes: the payload begins behind them

    // The header of `length` bytes at `p`; false for a type of neither
    // format, or fewer bytes than its format's header.
    static bool parse(const uint8_t *p, size_t length, Header *header);
};

// A spectrum datagram's header, its fields in host order. A spectrum is the
// datagrams of one `sample_counter` and `band`, block i's bins from bin
// block_start + i x block_size on.
struct SpectrumHeader {
    uint64_t sample_counter;    // the spectrum's first sample: with `band` it names the spectrum
    uint32_t sequence;          // the datagram's number: one more each, wrapping at 2^32
    uint16_t block_start;       // the first block's first bin
    uint16_t block_size;        // bins in each block
    uint8_t block_index;        // this datagram's block, below block_count
    uint8_t block_count;        // the spectrum's datagrams
    uint8_t band, fft_size, width, scale, shift;

    // The bytes of one of its bins: SPECTRUM_BIN16_SIZE or _BIN8_SIZE.
    size_t bin_bytes() const { return width == SPECTRUM_WIDTH_BITS16 ? SPECTRUM_BIN16_SIZE : SPECTRUM_BIN8_SIZE; }

    // The header of the datagram of `length` bytes at `p`; false for one
    // of another type, and for one that no spectrum has: a width, scale,
    // shift or fft_size the format lacks, no block or a block_index not
    // below block_count, blocks of no bin or beyond the spectrum's
    // 2^fft_size bins, or a length that is not the header and its
    // block_size bins.
    static bool parse(const uint8_t *p, size_t length, SpectrumHeader *header);
};

// The sets of `mask`'s channels (a bit each) that one IQ packet holds at
// the SDR's MTU of `sdr_mtu` bytes, its IPv4, UDP and IQ headers taken
// off, as the Python library's IQ.max_sets: 485 of one channel at 1500
// bytes, 242 of two; 0 when none fits, or more than the header's `sets`
// can count.
size_t iq_sets_in(size_t sdr_mtu, unsigned mask);

}  // namespace record

#endif /* __ZESDR_PLAY_NET_PACKET_H__ */
