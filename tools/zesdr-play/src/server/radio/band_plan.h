/*
 * band_plan.h: the spectrum engine's bands for the ranges a scan watches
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
 * A band plan, as the Python library's (host/zesdr_client/bandplan.py)
 * makes it, so that zesdr-play's [spectrum] scans what the library's
 * BandPlan scans for the same ranges: the ranges to watch, each a block,
 * turned into the spectrum engine's bands (ARCH-027), their LOs, the bins
 * each keeps and the scan's timing.
 *
 * A band keeps its middle bins, an eighth of them left out at each edge,
 * where the chip's filters roll off; the bins kept span 3/4 of the rate,
 * and the LOs of a block lie that far apart, a whole number of Hz, so that
 * its bands lie end to end. A block takes as many bands as cover its
 * range, centred on it. The bands of every block are at most the chip's
 * fast-lock profiles, each LO within the AD9361's, and no two blocks'
 * bands overlap; a plan that does not meet these is refused, its bands
 * counted before any is laid. The reasons are the library's; the plan's
 * numbers are the shared constants' (ARCH-098), which the library reads as
 * well, and a named band's blocks the settings reader's (bands.h).
 */

#ifndef __ZESDR_PLAY_SERVER_RADIO_BAND_PLAN_H__
#define __ZESDR_PLAY_SERVER_RADIO_BAND_PLAN_H__

#include <cstdint>
#include <optional>
#include <string>
#include <utility>
#include <vector>

#include "settings/settings.h"

namespace record {

// spectrum_start's fields for one plan at one FFT size and SDR MTU.
struct ScanSettings {
    uint32_t bands, dwell, delay, scan_wait;
    uint32_t block_start, block_size, block_count, width;
};

class BandPlan {
  public:
    // A block of the plan: its name, its band's text (none for a range of
    // [spectrum] ranges), its start and stop in Hz, its bands' LOs.
    struct Block {
        std::string name;
        std::optional<std::string> text;
        double start, stop;
        std::vector<uint64_t> los;
    };

    // The plan of [spectrum] (`spectrum`) at the receive rate `rate` in
    // Hz: its named band's blocks, as the reader resolved them, or its
    // ranges. Throws std::invalid_argument with the reason for a plan
    // that cannot be met.
    static BandPlan of(const SpectrumSettings &spectrum, double rate);

    uint64_t rate() const { return rate_; }                    // the sample rate in Hz
    const std::vector<Block> &blocks() const { return blocks_; }
    const std::vector<uint64_t> &los() const { return los_; }   // every band's LO, block after block
    size_t bands() const { return los_.size(); }

    // spectrum_start's fields for an FFT of 2^`fft_size` points and the
    // SDR's MTU `sdr_mtu` (net_get's): the bins kept, from an eighth of the
    // points on, in as few datagrams as fit slot 3's payload. Throws
    // std::invalid_argument for a dwell that holds no frame after the
    // delay, or an MTU that holds too few bins.
    ScanSettings settings(unsigned fft_size, unsigned sdr_mtu) const;

  private:
    // The plan of `blocks`, each without its LOs, at `rate`, with the
    // scan's timing of `scan`.
    BandPlan(uint64_t rate, std::vector<Block> blocks, const SpectrumSettings &scan);
    static uint64_t span_of(uint64_t rate);
    static unsigned blocks_of(unsigned kept, unsigned sdr_mtu);
    void check_los() const;
    void check_apart() const;

    uint64_t rate_, span_;
    std::vector<Block> blocks_;
    std::vector<uint64_t> los_;
    uint32_t dwell_, delay_, scan_wait_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_SERVER_RADIO_BAND_PLAN_H__ */
