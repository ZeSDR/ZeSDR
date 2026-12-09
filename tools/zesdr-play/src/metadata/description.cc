/*
 * description.cc: PREFIX.json: what the take's files hold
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

#include "metadata/description.h"

#include <algorithm>
#include <functional>

#include "metadata/json.h"
#include "util/config.h"

namespace record {

static std::string base_name(const std::string &path) { return path.substr(path.rfind('/') + 1); }

// The `play` table: the file, what was sent, and what the stream did with
// it.
static void write_play(Json &json, const PlayTotals &play)
{
    json.object("play");
    json.text("file", play.file);
    json.text("format", play.kind);
    json.integer("channels", play.channels);
    json.integer("first_counter", play.first_counter);
    json.integer("sets", play.sets);
    json.integer("zeros", play.zeros);
    json.integer("packets", play.packets);
    json.integer("payload_bytes", play.payload);
    json.integer("wire_bytes", play.wire);
    json.number("seconds", play.seconds, 3);
    json.integer("waits", play.waits);
    const char *const names[] = {"played", "late", "overflowing", "refused", "flushed", "lost"};
    const uint64_t counts[] = {play.played, play.late, play.overflowing, play.refused, play.flushed, play.lost()};
    for (size_t i = 0; i < sizeof counts / sizeof counts[0]; ++i)
        if (play.counted)
            json.integer(names[i], counts[i]);
        else
            json.null(names[i]);
    json.close();
}

void write_play_description(const std::string &path, const TakeTotals &totals, const PlayTotals &play)
{
    Json json;
    json.text("started", totals.started);
    json.text("ended", totals.ended);
    write_play(json, play);
    json.save(path);
}

// `rx`: the receive settings as the board reported them, the LO and the
// rate where `tuned`; the gain in dB, whole dB as receive sets it, one
// number where every channel has it, else one per channel, as [radio]
// rx.gain takes it; the bandwidth.
static void write_rx(Json &json, const ReceiveDescription &rx, bool tuned)
{
    json.object("rx");
    if (tuned) {
        json.integer("lo", rx.lo);
        json.integer("rate", rx.rate);
    }
    if (std::adjacent_find(rx.gain_mdb.begin(), rx.gain_mdb.end(), std::not_equal_to<int32_t>()) == rx.gain_mdb.end()) {
        json.number("gain", rx.gain_mdb.front() / kGainMdbPerDb, 0);
    } else {
        json.array("gain");
        for (int32_t mdb : rx.gain_mdb)
            json.number(nullptr, mdb / kGainMdbPerDb, 0);
        json.close();
    }
    json.integer("bandwidth", rx.bandwidth);
    json.close();
}

// `signals`: [waterfall]'s, as they were read.
static void write_signals(Json &json, const std::vector<Signal> &signals)
{
    json.array("signals");
    for (const Signal &s : signals) {
        json.object();
        json.text("group", s.group);
        json.text("name", s.name);
        json.integer("centre", s.centre);
        json.integer("half_width", s.half_width);
        json.close();
    }
    json.close();
}

const DownmixerDescription *DownmixDescription::of(int n) const
{
    const auto it = downmixers.find(n);
    return it == downmixers.end() ? nullptr : &it->second;
}

void write_description(const std::string &path, const Take &take, const TakeTotals &totals,
                       const std::vector<StreamFile> &files, const PlayTotals *play,
                       const DownmixDescription *downmix)
{
    const Layout &l = take.layout();
    // The files' layout (ARCH-124): one file of all the streams where
    // they share one, and a common rate where a slower stream was
    // interpolated to the fastest's.
    const bool multiplexed = files.size() > 1 && files[0].channels > 1;
    const bool common_rate =
        std::any_of(files.begin(), files.end(), [](const StreamFile &f) { return f.factor > 1; });
    Json json;
    // The take: its format, its layout, its source, its figures and its
    // end.
    json.text("format", std::string("sc16: interleaved little-endian 16-bit I and Q") +
                            (multiplexed ? ", the channels interleaved" : ", one file per stream"));
    json.text("layout", multiplexed ? "multiplex" : "streams");
    json.flag("common_rate", common_rate);
    json.text("source", l.source());
    json.text("started", totals.started);
    json.number("input_rate", totals.rate, 1);
    json.integer("first_counter", take.first_counter());
    json.integer("frames_in_a_packet", take.units());
    json.integer("packets", take.packets());
    json.integer("frames_lost", take.lost_units());
    json.integer("packets_ignored", totals.passed_over + take.ignored());
    json.integer("payload_bytes", totals.payload);
    json.integer("wire_bytes", totals.wire);
    json.integer("socket_dropped", totals.socket_dropped);
    json.integer("ring_refills", totals.ring_refills);
    json.text("ended", totals.ended);
    // Each stream: its name, and where zesdr-play set its downmixer up its
    // text, its offset and its centre; its file and its place in it, its
    // channel, its rate.
    json.array("streams");
    for (const StreamFile &f : files) {
        const int d = l.decimation(f.stream);
        const DownmixerDescription *set = downmix ? downmix->of(f.stream) : nullptr;
        json.object();
        json.text("name", set ? set->name : l.name(f.stream));
        if (set)
            json.text("text", set->text);
        if (l.type() == PACKET_TYPE_DMX_FRAMES)
            json.integer("downmixer", f.stream);
        if (set) {
            json.number("offset", static_cast<double>(set->offset), 0);
            json.number("centre", static_cast<double>(downmix->centre(*set)), 0);
        }
        json.text("file", base_name(f.path));
        if (f.channels > 1)
            json.integer("channel_index", f.position);
        json.text("channel", "rx" + std::to_string(l.channel(f.stream) + 1));
        json.integer("decimation", d);
        json.integer("interpolated", f.factor);
        json.number("rate", totals.rate * f.factor / d, 1);
        json.integer("samples", f.samples);
        json.number("seconds", f.samples * double(d) / f.factor / totals.rate, 3);
        json.close();
    }
    json.close();
    // The receive settings and the signals, where zesdr-play set the
    // downmixers up.
    if (downmix) {
        write_rx(json, downmix->rx, true);
        write_signals(json, downmix->signals);
    }
    if (play)
        write_play(json, *play);
    json.save(path);
}

// What the waterfall draws a take of spectra by (ARCH-123): `plan`, the
// plan laid, its blocks each with its band's text (null for a range);
// `scan`, the timing committed; `rx`, the gain and the bandwidth;
// `signals`.
static void write_scan(Json &json, const ScanDescription &d)
{
    // The plan.
    json.object("plan");
    json.integer("rate", d.plan.rate());
    json.array("bands");
    for (uint64_t lo : d.plan.los())
        json.integer(nullptr, lo);
    json.close();
    json.array("blocks");
    for (const BandPlan::Block &b : d.plan.blocks()) {
        json.object();
        json.text("name", b.name);
        if (b.text)
            json.text("text", *b.text);
        else
            json.null("text");
        json.integer("start", static_cast<uint64_t>(b.start));
        json.integer("stop", static_cast<uint64_t>(b.stop));
        json.integer("bands", b.los.size());
        json.close();
    }
    json.close();
    json.close();

    // The scan's timing.
    json.object("scan");
    json.integer("dwell", d.scan.dwell);
    json.integer("delay", d.scan.delay);
    json.integer("scan_wait", d.scan.scan_wait);
    json.close();

    // The receive gain and bandwidth, and the signals.
    write_rx(json, d.rx, false);
    write_signals(json, d.signals);
}

void write_spectrum_description(const std::string &path, const SpectrumTake &take, const TakeTotals &totals,
                                uint64_t spectra, const ScanDescription *scan)
{
    const SpectrumHeader &s = take.settings();
    Json json;
    // The take: its records' settings and size.
    json.text("format", "spectra");
    json.text("source", "spectrum");
    json.text("started", totals.started);
    json.integer("fft_size", s.fft_size);
    json.integer("width", s.width);
    json.integer("scale", s.scale);
    json.integer("shift", s.shift);
    json.integer("first_bin", s.block_start);
    json.integer("bins", take.bins());
    json.integer("record_bytes", take.record_bytes());
    // What was written, taken and lost, and the take's end.
    json.integer("spectra", spectra);
    json.integer("spectra_incomplete", take.incomplete());
    json.integer("packets", take.packets());
    json.integer("datagrams_lost", take.lost());
    json.integer("packets_ignored", totals.passed_over + take.ignored());
    json.integer("payload_bytes", totals.payload);
    json.integer("wire_bytes", totals.wire);
    json.integer("socket_dropped", totals.socket_dropped);
    json.integer("ring_refills", totals.ring_refills);
    json.text("ended", totals.ended);
    // The rate, when [record] rate gave it, and a bin's width at it.
    if (totals.rate > 0) {
        json.number("input_rate", totals.rate, 1);
        json.number("bin_hz", totals.rate / static_cast<double>(uint64_t(1) << s.fft_size), 3);
    } else {
        json.null("input_rate");
        json.null("bin_hz");
    }
    if (scan)
        write_scan(json, *scan);
    json.save(path);
}

}  // namespace record
