/*
 * band_plan.cc: the spectrum engine's bands for the ranges a scan watches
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
 * Compiled without -ffast-math (Makefile): the LOs are rounded half to
 * even, as Python's round() does, and the ranges are checked to be finite.
 */

#include "server/radio/band_plan.h"

#include <algorithm>
#include <cmath>
#include <cstdio>
#include <iterator>
#include <numeric>
#include <stdexcept>

#include "spectrum_format.h"
#include "util/common.h"
#include "zesdr_constants.h"

namespace record {

// Bits in a byte, and a bin's width: its whole value, 16 bits.
const unsigned kPlanByteBits = 8;
const unsigned kPlanWidth = SPECTRUM_WIDTH_BITS16;
// A count of bands a reason writes in full, at most.
const size_t kPlanCountShown = 1000;

// `hz` in MHz, as the reasons write it.
static std::string mhz(double hz)
{
    char text[32];
    snprintf(text, sizeof text, "%g", hz / 1e6);
    return text;
}

// A count of bands as the reasons write it: beyond a scan's many, only
// that it is.
static std::string bands_text(size_t count)
{
    return count <= kPlanCountShown ? std::to_string(count) : "more than " + std::to_string(kPlanCountShown);
}

BandPlan BandPlan::of(const SpectrumSettings &spectrum, double rate)
{
    // The rate, whole Hz above 0.
    if (!std::isfinite(rate) || rate <= 0 || std::floor(rate) != rate)
        throw std::invalid_argument("the rate: " + mhz(rate) + " MHz is no whole number of Hz above 0");

    // The named band's blocks with their names and texts (the reader
    // resolved them), or the ranges, each named by its range in MHz and
    // without a text.
    std::vector<Block> blocks;
    for (const BandBlock &b : spectrum.preset_blocks)
        blocks.push_back({b.name, b.text, static_cast<double>(b.start), static_cast<double>(b.stop), {}});
    if (spectrum.preset.empty())
        for (const auto &r : spectrum.ranges)
            blocks.push_back({mhz(r.first) + " to " + mhz(r.second) + " MHz", std::nullopt, r.first, r.second, {}});
    return BandPlan(static_cast<uint64_t>(rate), std::move(blocks), spectrum);
}

BandPlan::BandPlan(uint64_t rate, std::vector<Block> blocks, const SpectrumSettings &scan)
    : rate_(rate), span_(span_of(rate)), blocks_(std::move(blocks)), dwell_(scan.dwell), delay_(scan.delay),
      scan_wait_(scan.scan_wait)
{
    // Every range a range: finite, its start above 0 and below its stop.
    if (blocks_.empty())
        throw std::invalid_argument("a plan needs a range at least");
    for (const Block &b : blocks_)
        if (!std::isfinite(b.start) || !std::isfinite(b.stop) || !(0 < b.start && b.start < b.stop))
            throw std::invalid_argument(b.name + ": " + mhz(b.start) + " to " + mhz(b.stop) +
                                        " MHz is no range: its start must lie above 0 and below its stop");

    // The bands each range needs, counted before any LO is laid; a range
    // too wide to count is refused as more than a scan has.
    std::vector<double> counts;
    double total = 0;
    for (const Block &b : blocks_) {
        counts.push_back(std::ceil((b.stop - b.start) / static_cast<double>(span_)));
        total += counts.back();
    }
    if (total > ZESDR_BAND_PLAN_BANDS) {
        std::string each;
        for (size_t k = 0; k < blocks_.size(); ++k)
            each += (k ? ", " : "") + blocks_[k].name + " " +
                    bands_text(counts[k] > kPlanCountShown ? kPlanCountShown + 1 : static_cast<size_t>(counts[k]));
        throw std::invalid_argument(
            "the ranges need " + bands_text(total > kPlanCountShown ? kPlanCountShown + 1 : static_cast<size_t>(total)) +
            " bands of " + mhz(static_cast<double>(span_)) + " MHz (" + each + "), and a scan has " +
            std::to_string(ZESDR_BAND_PLAN_BANDS) +
            " at most, the chip's fast-lock profiles: narrow the ranges or raise the rate");
    }

    // The blocks: each range's LOs, span_ apart, centred on it, rounded
    // half to even to whole Hz.
    for (size_t k = 0; k < blocks_.size(); ++k) {
        Block &block = blocks_[k];
        const size_t count = static_cast<size_t>(counts[k]);
        const double first = std::nearbyint((block.start + block.stop) / 2 -
                                            static_cast<double>(count - 1) * static_cast<double>(span_) / 2);
        for (size_t b = 0; b < count; ++b)
            block.los.push_back(static_cast<uint64_t>(first) + b * span_);
        los_.insert(los_.end(), block.los.begin(), block.los.end());
    }
    check_los();
    check_apart();
}

uint64_t BandPlan::span_of(uint64_t rate)
{
    // 3/4 of the rate, a whole number of Hz, or a refusal naming the step
    // of rates that keep one.
    const uint64_t kept = ZESDR_BAND_PLAN_EDGE_DIVISOR - 2;
    if (rate * kept % ZESDR_BAND_PLAN_EDGE_DIVISOR)
        throw std::invalid_argument("the rate: " + std::to_string(rate) +
                                    " Hz keeps no whole number of Hz in a band; a multiple of " +
                                    std::to_string(ZESDR_BAND_PLAN_EDGE_DIVISOR / std::gcd(kept, ZESDR_BAND_PLAN_EDGE_DIVISOR)) + " Hz does");
    return rate * kept / ZESDR_BAND_PLAN_EDGE_DIVISOR;
}

void BandPlan::check_los() const
{
    for (const Block &b : blocks_)
        for (uint64_t lo : b.los)
            if (lo < ZESDR_RADIO_LO_MIN || lo > ZESDR_RADIO_LO_MAX)
                throw std::invalid_argument(b.name + ": a band's LO at " + mhz(static_cast<double>(lo)) +
                                            " MHz lies outside the AD9361's " + mhz(ZESDR_RADIO_LO_MIN) + " to " +
                                            mhz(ZESDR_RADIO_LO_MAX) + " MHz");
}

void BandPlan::check_apart() const
{
    // Each block's reach: from its first band's lowest bin kept to its
    // last band's highest, in rising order.
    struct Reach {
        double low, high;
        const std::string *name;
    };
    std::vector<Reach> laid;
    const double half = static_cast<double>(span_) / 2;
    for (const Block &b : blocks_)
        laid.push_back({static_cast<double>(b.los.front()) - half, static_cast<double>(b.los.back()) + half, &b.name});
    std::sort(laid.begin(), laid.end(), [](const Reach &a, const Reach &b) {
        return a.low != b.low ? a.low < b.low : (a.high != b.high ? a.high < b.high : *a.name < *b.name);
    });

    // No two that overlap.
    for (size_t k = 1; k < laid.size(); ++k)
        if (laid[k].low < laid[k - 1].high)
            throw std::invalid_argument(*laid[k - 1].name + " and " + *laid[k].name + " overlap once laid in bands of " +
                                        mhz(static_cast<double>(span_)) + " MHz (" + mhz(laid[k - 1].low) + " to " +
                                        mhz(laid[k - 1].high) + " and " + mhz(laid[k].low) + " to " +
                                        mhz(laid[k].high) + " MHz): make them one range");
}

unsigned BandPlan::blocks_of(unsigned kept, unsigned sdr_mtu)
{
    // The bins a datagram holds at the SDR's MTU, then the fewest equal
    // blocks of `kept` within it.
    const size_t overhead = kUdpHeader + kIpv4Header + SPECTRUM_HEADER_SIZE;
    const size_t fit = sdr_mtu > overhead ? (sdr_mtu - overhead) / (kPlanWidth / kPlanByteBits) : 0;
    for (unsigned count = 1; count <= kept && count <= SPECTRUM_BLOCK_COUNT_MAX; ++count)
        if (kept % count == 0 && kept / count <= fit)
            return count;
    throw std::invalid_argument("an SDR MTU of " + std::to_string(sdr_mtu) + " bytes carries " + std::to_string(kept) +
                                " bins in no more than " + std::to_string(SPECTRUM_BLOCK_COUNT_MAX) + " datagrams");
}

ScanSettings BandPlan::settings(unsigned fft_size, unsigned sdr_mtu) const
{
    // The bins kept and their datagrams.
    if (fft_size > SPECTRUM_FFT_SIZE_MAX)
        throw std::invalid_argument("an FFT of 2^" + std::to_string(fft_size) + " points is more than the format's");
    const uint32_t points = uint32_t(1) << fft_size;
    const uint32_t start = points / ZESDR_BAND_PLAN_EDGE_DIVISOR;
    const unsigned count = blocks_of(points - 2 * start, sdr_mtu);

    // The timing: no delay for one band, which does not hop; a dwell of
    // one frame after the delay by default.
    const uint32_t delay = bands() == 1 ? 0 : delay_;
    const uint64_t frame = uint64_t(delay) + points;
    const uint64_t dwell = dwell_ ? dwell_ : frame;
    if (dwell < frame)
        throw std::invalid_argument("a dwell of " + std::to_string(dwell) + " samples holds no frame of " +
                                    std::to_string(points) + " after the delay of " + std::to_string(delay));
    if (dwell > UINT32_MAX)
        throw std::invalid_argument("a dwell of " + std::to_string(dwell) + " samples is more than a request takes");
    return ScanSettings{static_cast<uint32_t>(bands()), static_cast<uint32_t>(dwell), delay, scan_wait_,
                        start, (points - 2 * start) / count, count, kPlanWidth};
}

}  // namespace record
