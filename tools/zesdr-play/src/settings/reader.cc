/*
 * reader.cc: the settings file read, its tables and keys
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

#include "settings/reader.h"

#include <algorithm>
#include <cmath>
#include <regex>
#include <stdexcept>
#include <string>
#include <vector>

#include "dmx_format.h"
#include "iq_format.h"
#include "layout/layout.h"
#include "server/auth/pins.h"
#include "server/radio/band_plan.h"
#include "server/radio/bands.h"
#include "settings/merge.h"
#include "settings/value.h"
#include "util/config.h"
#include "zesdr_constants.h"

namespace record {

// The tables that set the radio up or play on it, which only the server's
// client can do.
const std::vector<std::string> kServerTables = {"radio", "downmix", "spectrum", "play"};

// Every tool's tables (ARCH-121): zesdr-play's and the bands'.
const char *const kSettingsTables[] = {"take", "record", "server", "radio", "downmix",
                                       "spectrum", "play", "band", "waterfall"};


// Whether `name` is among `names`.
static bool among(const std::vector<std::string> &names, const std::string &name)
{
    return std::find(names.begin(), names.end(), name) != names.end();
}

// The streams [record] frequency names: rx1, rx2, and the downmixers by
// their numbers where no [downmix.<name>] sets them up (a take of a radio
// set up by someone else); a downmixer the tool sets up has its centre
// from the radio's LO and its offset, and takes none (ARCH-124).
static std::vector<std::string> stream_names(const Settings &settings)
{
    std::vector<std::string> names = Layout::names();
    if (!settings.downmix.empty())
        names.resize(IQ_CHANNELS_MAX);
    return names;
}

// `node` as a table, refused otherwise, saying what `key` takes.
static const toml::table &table_of(const toml::node &node, const std::string &key, const char *example)
{
    const toml::table *table = node.as_table();
    if (!table)
        throw Refused(node.source(), key + " takes a table, " + std::string(example));
    return *table;
}

// [record] frequency: a table of streams, each a centre in whole Hz; the
// streams' names are checked once every table is read (check_frequencies).
static void read_frequencies(const toml::node &node, RecordSettings *record)
{
    const std::string key = "[record] frequency";
    const toml::table *table = node.as_table();
    if (!table)
        throw Refused(node.source(), key + " takes a table of streams, { rx1 = 2.4e9 }");
    for (auto &&entry : *table) {
        const std::string name(entry.first.str());
        record->frequency[name] = hz(entry.second, key + " " + name, 0);
    }
}

// [record] frequency's streams, each one the take can have
// (stream_names()), refused at its key otherwise.
static void check_frequencies(const toml::table &file, const Settings &settings)
{
    const toml::table *table = file.at_path("record.frequency").as_table();
    if (!table)
        return;
    const std::vector<std::string> names = stream_names(settings);
    for (auto &&entry : *table) {
        const std::string name(entry.first.str());
        if (among(names, name))
            continue;
        for (const auto &each : settings.downmix)
            if (each.second.name == name)
                throw Refused(entry.first.source(), "[record] frequency " + name +
                              ": a downmixer the tool sets up takes its centre from [radio] and its offset");
        std::string all;
        for (const std::string &one : names)
            all += (all.empty() ? "" : ", ") + one;
        throw Refused(entry.first.source(), "[record] frequency has no stream " + name + ": " + all);
    }
}

// The keys of [take].
static void read_take(const toml::table &table, TakeSettings *take)
{
    for (auto &&entry : table) {
        const std::string name(entry.first.str());
        const std::string key = "[take] " + name;
        const toml::node &value = entry.second;
        if (name == "port")
            take->port = static_cast<int>(whole(value, key, 1, kPortMax));
        else if (name == "bind")
            take->bind = text(value, key);
        else if (name == "out")
            take->out = text(value, key);
        else if (name == "seconds")
            take->seconds = number(value, key);
        else if (name == "idle")
            take->idle = number(value, key);
        else if (name == "mbit")
            take->mbit = number(value, key);
        else if (name == "silent")
            take->silent = flag(value, key);
        else if (name == "plain")
            take->plain = flag(value, key);
        else
            throw Refused(entry.first.source(), "[take] has no key " + name);
    }
}

// The keys of [record].
static void read_record(const toml::table &table, RecordSettings *record)
{
    for (auto &&entry : table) {
        const std::string name(entry.first.str());
        const std::string key = "[record] " + name;
        const toml::node &value = entry.second;
        if (name == "rate")
            record->rate = hz(value, key, 1);
        else if (name == "buffer")
            record->buffer_mib = whole(value, key, 1, kSocketMiBMax);
        else if (name == "ring")
            record->ring_mib = whole(value, key, 1, kRingMiBMax);
        else if (name == "file_buffer")
            record->file_buffer_mib = whole(value, key, 1, kFileBufferMiBMax);
        else if (name == "common_rate")
            record->common_rate = flag(value, key);
        else if (name == "multiplex")
            record->multiplex = flag(value, key);
        else if (name == "sigmf")
            record->sigmf = flag(value, key);
        else if (name == "frequency")
            read_frequencies(value, record);
        else if (name == "source")
            record->source = word(value, key, {kSourceIq, kSourceDownmix, kSourceSpectrum});
        else if (name == "channels")
            record->channels = static_cast<unsigned>(whole(value, key, 1, (1 << IQ_CHANNELS_MAX) - 1));
        else
            throw Refused(entry.first.source(), "[record] has no key " + name);
    }
    record->given = true;
}

// The keys of [play]: the file, its channels, the lead and the repeats.
static void read_play(const toml::table &table, PlaySettings *play)
{
    play->given = true;
    for (auto &&entry : table) {
        const std::string name(entry.first.str());
        const std::string key = "[play] " + name;
        const toml::node &value = entry.second;
        if (name == "file")
            play->file = text(value, key);
        else if (name == "channels")
            play->channels = static_cast<unsigned>(whole(value, key, 1, (1 << IQ_CHANNELS_MAX) - 1));
        else if (name == "lead")
            play->lead = number(value, key);
        else if (name == "repeat")
            play->repeat = static_cast<uint64_t>(whole(value, key, 0, kRequestFieldMax));
        else
            throw Refused(entry.first.source(), "[play] has no key " + name);
    }

    // A lead of more than nothing, and within an hour.
    if (const toml::node *lead = table.get("lead"); lead && (play->lead <= 0 || play->lead > kPlayLeadMax))
        throw Refused(lead->source(), "[play] lead takes seconds above 0, at most " +
                                          std::to_string(static_cast<int>(kPlayLeadMax)));
}

// [server] fingerprint: a fingerprint, 64 hex digits, either case.
static std::string fingerprint(const toml::node &value, const std::string &key)
{
    const std::string digits = text(value, key);
    if (!is_fingerprint(digits))
        throw Refused(value.source(), key + " takes the certificate's SHA-256, " + std::to_string(ZESDR_FINGERPRINT_DIGITS) +
                                          " hex digits, as the board's console prints it");
    return digits;
}

// The keys of [server].
static void read_server(const toml::table &table, ServerSettings *server)
{
    server->given = true;
    for (auto &&entry : table) {
        const std::string name(entry.first.str());
        const std::string key = "[server] " + name;
        const toml::node &value = entry.second;
        if (name == "device")
            server->device = text(value, key);
        else if (name == "key")
            server->key = text(value, key);
        else if (name == "token")
            server->token = text(value, key);
        else if (name == "fingerprint")
            server->fingerprint = fingerprint(value, key);
        else
            throw Refused(entry.first.source(), "[server] has no key " + name);
    }
}

// A gain in dB: one number for every channel, or an array of numbers, one
// per channel of the mode (checked once the mode is known).
static std::vector<double> gains(const toml::node &value, const std::string &key)
{
    // Each a number within what a request holds.
    const auto gain = [&key](const toml::node &one) {
        const double db = signed_number(one, key);
        if (std::fabs(db) > kGainDbMax)
            throw Refused(one.source(), key + " takes a gain within " + std::to_string(static_cast<int>(kGainDbMax)) +
                                            " dB of 0");
        return db;
    };

    // One, or an array of them.
    const toml::array *array = value.as_array();
    if (!array)
        return {gain(value)};
    std::vector<double> each;
    for (const toml::node &one : *array)
        each.push_back(gain(one));
    if (each.empty())
        throw Refused(value.source(), key + " takes a number, or one per channel");
    return each;
}

// [radio] rx or tx: a table of the direction's settings.
static void read_path(const toml::node &node, const std::string &key, PathSettings *path)
{
    const toml::table &table = table_of(node, key, "{ lo = 2.42e9, bandwidth = 10e6, gain = 20 }");
    for (auto &&entry : table) {
        const std::string name(entry.first.str());
        const std::string sub = key + " " + name;
        const toml::node &value = entry.second;
        if (name == "channel")
            path->channel = static_cast<unsigned>(whole(value, sub, 1, IQ_CHANNELS_MAX));
        else if (name == "lo")
            path->lo = hz(value, sub, 1);
        else if (name == "bandwidth")
            path->bandwidth = hz(value, sub, 1, kRequestFieldMax);
        else if (name == "gain")
            path->gain = gains(value, sub);
        else
            throw Refused(entry.first.source(), key + " has no key " + name);
    }
}

// The keys of [radio].
static void read_radio(const toml::table &table, RadioSettings *radio)
{
    radio->given = true;
    for (auto &&entry : table) {
        const std::string name(entry.first.str());
        const std::string key = "[radio] " + name;
        const toml::node &value = entry.second;
        if (name == "mode")
            radio->mode = word(value, key, {kMode2r2t, kMode1r1t});
        else if (name == "rate")
            radio->rate = hz(value, key, 1, kRequestFieldMax);
        else if (name == "rx")
            read_path(value, key, &radio->rx);
        else if (name == "tx")
            read_path(value, key, &radio->tx);
        else
            throw Refused(entry.first.source(), "[radio] has no key " + name);
    }
}

// The keys of a downmixer's table, in the order a refusal names those
// missing.
const char *const kDownmixKeys[] = {"downmixer", "text", "channel", "offset", "decimation"};

// The decimations the downmixers' format has, 2^code from its lowest to a
// frame's.
static std::vector<int64_t> decimations()
{
    std::vector<int64_t> all;
    for (int64_t d = int64_t(1) << DMX_CODE_MIN; d <= DMX_FRAME_INSTANTS; d *= 2)
        all.push_back(d);
    return all;
}

// [downmix.<name>] decimation: one of decimations().
static unsigned decimation(const toml::node &value, const std::string &key)
{
    const std::vector<int64_t> all = decimations();
    const int64_t v = whole(value, key, all.front(), all.back());
    if (std::count(all.begin(), all.end(), v))
        return static_cast<unsigned>(v);
    std::string listed;
    for (int64_t d : all)
        listed += (listed.empty() ? "" : ", ") + std::to_string(d);
    throw Refused(value.source(), key + " takes one of " + listed + ", not " + std::to_string(v));
}

// One downmixer's table, `name` its key in [downmix]: its name as a
// band's (ARCH-124), each key in its type and range, all five needed, a
// text that is empty taken as none.
static DownmixerSettings read_downmixer(const std::string &name, const toml::node &node, unsigned *downmixer)
{
    // Its name and its table.
    const std::string key = "[downmix." + name + "]";
    if (!std::regex_match(name, std::regex(ZESDR_BAND_NAME_PATTERN)))
        throw Refused(node.source(), key + ": a downmixer's name is lower-case words or digits joined by -");
    if (among(Layout::names(), name))
        throw Refused(node.source(), key + ": " + name + " names another stream, an IQ channel or a downmixer's number");
    const toml::table &table = table_of(
        node, key, "{ downmixer = 0, text = \"BeiDou B1I\", channel = \"rx1\", offset = -21.36e6, decimation = 16 }");

    // Its keys.
    DownmixerSettings d{name, "", "", 0, 0};
    for (auto &&entry : table) {
        const std::string sub(entry.first.str());
        const std::string named = key + " " + sub;
        if (sub == "downmixer")
            *downmixer = static_cast<unsigned>(whole(entry.second, named, 0, DMX_DOWNMIXERS - 1));
        else if (sub == "text")
            d.text = text(entry.second, named);
        else if (sub == "channel")
            d.channel = word(entry.second, named, {"rx1", "rx2"});
        else if (sub == "offset")
            d.offset = signed_hz(entry.second, named);
        else if (sub == "decimation")
            d.decimation = decimation(entry.second, named);
        else
            throw Refused(entry.first.source(), key + " has no key " + sub);
    }

    // All five, the text not empty.
    std::string missing;
    for (const char *k : kDownmixKeys)
        if (!table.contains(k) || (std::string(k) == "text" && d.text.empty()))
            missing += (missing.empty() ? "" : ", ") + std::string(k);
    if (!missing.empty())
        throw Refused(node.source(), key + " needs " + missing);
    return d;
}

// Whether `a` comes after `b` in the files: a later file of `paths`, or a
// later line of one file.
static bool after(const toml::source_region &a, const toml::source_region &b, const std::vector<std::string> &paths)
{
    const auto rank = [&paths](const toml::source_region &where) {
        return where.path ? std::find(paths.begin(), paths.end(), *where.path) - paths.begin() : 0;
    };
    return rank(a) != rank(b) ? rank(a) > rank(b) : a.begin.line > b.begin.line;
}

// [downmix]: a table per downmixer, by its name (ARCH-124), kept by the
// downmixer's number; two tables of one downmixer refused at the later's
// line in the files `paths`.
static void read_downmix(const toml::table &table, const std::vector<std::string> &paths,
                         std::map<unsigned, DownmixerSettings> *downmix)
{
    std::map<unsigned, const toml::node *> where;   // each downmixer's table
    for (auto &&entry : table) {
        unsigned n = 0;
        const DownmixerSettings d = read_downmixer(std::string(entry.first.str()), entry.second, &n);
        if (where.count(n)) {
            // The later of the two refused, naming the earlier.
            const bool later = after(entry.second.source(), where[n]->source(), paths);
            const std::string &late = later ? d.name : (*downmix)[n].name;
            const std::string &early = later ? (*downmix)[n].name : d.name;
            const toml::node &second = later ? entry.second : *where[n];
            throw Refused(second.source(), "[downmix." + late + "] sets downmixer " + std::to_string(n) +
                                               ", as [downmix." + early + "] does");
        }
        where[n] = &entry.second;
        (*downmix)[n] = d;
    }
}

// [waterfall] signals: an array of tables, each a signal's group, name,
// centre and half_width in whole Hz above 0, all four and no other key, as
// the Python library read them (ARCH-121).
static std::vector<Signal> read_signals(const toml::node &value)
{
    const std::string key = "[waterfall] signals";
    const toml::array *array = value.as_array();
    if (!array || !std::all_of(array->begin(), array->end(), [](const toml::node &one) { return one.is_table(); }))
        throw Refused(value.source(), key + " takes [[waterfall.signals]] tables");
    std::vector<Signal> signals;
    for (const toml::node &node : *array) {
        // Its keys: no other, and all four.
        const toml::table &one = *node.as_table();
        for (auto &&entry : one) {
            const std::string name(entry.first.str());
            if (name != "group" && name != "name" && name != "centre" && name != "half_width")
                throw Refused(entry.first.source(), key + " has no key " + name);
        }
        if (one.size() != 4)
            throw Refused(one.source(), key + " takes group, name, centre and half_width, all four");

        // Their values.
        signals.push_back({text(*one.get("group"), key + " group"), text(*one.get("name"), key + " name"),
                           static_cast<uint64_t>(hz(*one.get("centre"), key + " centre", 1)),
                           static_cast<uint64_t>(hz(*one.get("half_width"), key + " half_width", 1))});
    }
    return signals;
}

// The keys of [waterfall]: its signals.
static void read_waterfall(const toml::table &table, std::vector<Signal> *signals)
{
    for (auto &&entry : table) {
        const std::string name(entry.first.str());
        if (name != "signals")
            throw Refused(entry.first.source(), "[waterfall] has no key " + name);
        *signals = read_signals(entry.second);
    }
}

// [spectrum] ranges: an array of [start, stop] in Hz.
static std::vector<std::pair<double, double> > read_ranges(const toml::node &value, const std::string &key)
{
    const std::string takes = " takes an array of [start, stop] in Hz, [[1164e6, 1215e6]]";
    const toml::array *array = value.as_array();
    if (!array || array->empty())
        throw Refused(value.source(), key + takes);
    std::vector<std::pair<double, double> > ranges;
    for (const toml::node &one : *array) {
        const toml::array *pair = one.as_array();
        if (!pair || pair->size() != 2)
            throw Refused(one.source(), key + takes);
        ranges.emplace_back(hz(*pair->get(0), key, 1), hz(*pair->get(1), key, 1));
    }
    return ranges;
}

// The keys of [spectrum].
static void read_spectrum(const toml::table &table, SpectrumSettings *spectrum)
{
    spectrum->given = true;
    for (auto &&entry : table) {
        const std::string name(entry.first.str());
        const std::string key = "[spectrum] " + name;
        const toml::node &value = entry.second;
        if (name == "preset")
            spectrum->preset = text(value, key);
        else if (name == "ranges")
            spectrum->ranges = read_ranges(value, key);
        else if (name == "dwell")
            spectrum->dwell = static_cast<uint32_t>(whole(value, key, 1, kRequestFieldMax));
        else if (name == "delay")
            spectrum->delay = static_cast<uint32_t>(whole(value, key, 0, kRequestFieldMax));
        else if (name == "scan_wait")
            spectrum->scan_wait = static_cast<uint32_t>(whole(value, key, 0, kRequestFieldMax));
        else
            throw Refused(entry.first.source(), "[spectrum] has no key " + name);
    }
}

void check_tables(const toml::table &file)
{
    for (auto &&entry : file) {
        const std::string name(entry.first.str());
        if (!entry.second.is_table())
            throw Refused(entry.first.source(), "a key outside a table: " + name);
        if (std::find(std::begin(kSettingsTables), std::end(kSettingsTables), name) == std::end(kSettingsTables))
            throw Refused(entry.first.source(), "no table [" + name + "]");
    }
}

// The file's tables, each some tool's, each of zesdr-play's read by its
// keys, from the files `paths`; the bands' read by bands.h.
static void read_tables(const toml::table &file, const std::vector<std::string> &paths, Settings *settings)
{
    check_tables(file);
    for (auto &&entry : file) {
        const std::string name(entry.first.str());
        const toml::table *table = entry.second.as_table();
        if (name == "take")
            read_take(*table, &settings->take);
        else if (name == "record")
            read_record(*table, &settings->record);
        else if (name == "server")
            read_server(*table, &settings->server);
        else if (name == "radio")
            read_radio(*table, &settings->radio);
        else if (name == "downmix")
            read_downmix(*table, paths, &settings->downmix);
        else if (name == "spectrum")
            read_spectrum(*table, &settings->spectrum);
        else if (name == "play")
            read_play(*table, &settings->play);
        else if (name == "waterfall")
            read_waterfall(*table, &settings->signals);
    }
}

// The node at `path` of the file ("radio.rx.channel"), or null.
static const toml::node *at(const toml::table &file, const char *path)
{
    return file.at_path(path).node();
}

// Without [server] nothing sets the radio or plays on it: its tables and
// [record]'s keys of the server refused, the port the slot sends to
// needed.
static void check_without_server(const toml::table &file, const Settings &settings)
{
    for (const std::string &name : kServerTables)
        if (const toml::node *node = at(file, name.c_str()))
            throw Refused(node->source(), "[" + name + "] needs [server]: nothing else sets the radio up or plays");
    for (const std::string name : {"source", "channels"})
        if (const toml::node *node = at(file, ("record." + name).c_str()))
            throw Refused(node->source(), "[record] " + name + " needs [server]");
    if (!settings.take.port)
        throw std::invalid_argument("[take] port is needed, 1 to " + std::to_string(kPortMax) +
                                    ", or [server], which points the slot at a port of its own");
}

// A direction's channel and gains, against the mode.
static void check_path(const toml::table &file, const RadioSettings &radio, const char *name, const PathSettings &path)
{
    const std::string key = std::string("[radio] ") + name;
    const std::string table = std::string("radio.") + name;
    if (radio.mode == kMode2r2t)
        if (const toml::node *node = at(file, (table + ".channel").c_str()))
            throw Refused(node->source(), key + " channel is for 1r1t alone: 2r2t has both");
    if (path.gain.size() > 1 && path.gain.size() != radio.channels())
        throw Refused(at(file, (table + ".gain").c_str())->source(),
                      key + " gain takes a number, or " + std::to_string(radio.channels()) + " in " + radio.mode +
                          ", one per channel");
}

// [play]: its file named, the IQ stream alone recorded beside it (full
// duplex on slot 1), a rate to check the file against and to pace it by,
// and in 1R1T transmit's one channel.
static void check_play(const toml::table &file, const Settings &settings)
{
    const toml::node *play = at(file, "play");
    if (settings.play.file.empty())
        throw Refused(play->source(), "[play] needs its file, a 16-bit WAV or a recording's .sc16");
    if (settings.record.given && settings.record.source != kSourceIq) {
        const toml::node *source = at(file, "record.source");
        throw Refused(source->source(), "[play] records beside it the IQ stream alone, [record] source = \"" +
                                            std::string(kSourceIq) + "\": full duplex on slot 1");
    }
    if (!settings.record.rate)
        throw Refused(play->source(), "[play] needs [radio] rate: the file's rate is checked against it, and its "
                                      "sets are paced by it");
    const unsigned one = 1u << (settings.radio.tx.channel - 1);
    if (settings.radio.mode == kMode1r1t && settings.play.channels != one) {
        const toml::node *channels = at(file, "play.channels");
        throw Refused(channels->source(), "[play] channels in 1r1t is transmit's channel, " + std::to_string(one));
    }
}

// With [server]: the source and its table go together, [record] channels
// with the IQ stream alone, the radio's gains for its mode, the play's
// file, rate and channels, the scan's plan one that can be met.
static void check_with_server(const toml::table &file, const Settings &settings)
{
    // The source's table, and no other's.
    const std::string &source = settings.record.source;
    const toml::node *where = at(file, "record.source");
    const toml::source_region line = where ? where->source() : file.source();
    for (const char *name : {kSourceDownmix, kSourceSpectrum})
        if (const toml::node *node = at(file, name); node && source != name)
            throw Refused(node->source(), "[" + std::string(name) + "] needs [record] source = \"" + name + "\"");
    if (source == kSourceDownmix && settings.downmix.empty())
        throw Refused(line, "[record] source = \"downmix\" needs [downmix.<name>], a table per downmixer");
    if (source != kSourceIq)
        if (const toml::node *node = at(file, "record.channels"))
            throw Refused(node->source(), "[record] channels is for source = \"iq\" alone");

    // The radio's directions, and what plays on it.
    check_path(file, settings.radio, "rx", settings.radio.rx);
    check_path(file, settings.radio, "tx", settings.radio.tx);
    if (settings.play.given)
        check_play(file, settings);

    // The scan: its plan at the radio's rate.
    if (source != kSourceSpectrum)
        return;
    const toml::node *spectrum = at(file, "spectrum");
    if (!spectrum)
        throw Refused(line, "[record] source = \"spectrum\" needs [spectrum], the scan");
    if (settings.spectrum.preset.empty() == settings.spectrum.ranges.empty())
        throw Refused(spectrum->source(), "[spectrum] takes preset or ranges, one of them");
    if (!settings.radio.rate)
        throw Refused(spectrum->source(), "[spectrum] needs [radio] rate, the rate its bands are laid at");
    try {
        BandPlan::of(settings.spectrum, settings.radio.rate);
    } catch (const std::invalid_argument &e) {
        throw Refused(spectrum->source(), "[spectrum]: " + std::string(e.what()));
    }
}

// [spectrum] preset: the named band's blocks, from `bands`, into
// `spectrum`; refused at the key for a name that is no band.
static void resolve_preset(const toml::table &file, const Bands &bands, SpectrumSettings *spectrum)
{
    if (spectrum->preset.empty())
        return;
    if (!bands.has(spectrum->preset)) {
        std::string all;
        for (const std::string &name : bands.names())
            all += (all.empty() ? "" : ", ") + name;
        throw Refused(at(file, "spectrum.preset")->source(),
                      "[spectrum] preset: no band '" + spectrum->preset + "': " + all);
    }
    spectrum->preset_blocks = bands.blocks(spectrum->preset);
}

Settings read_settings(const std::vector<std::string> &paths)
{
    // The files parsed as TOML and merged (ARCH-121): a mistake of their
    // syntax named at its file and line. What no file gives a line for is
    // named after the last file.
    toml::table file = read_settings_files(paths);
    const std::string &last = paths.back();

    // Their tables and keys, each in its type and range, the bands of every
    // layer and the scan's named band, then what they need of each other.
    Settings settings;
    try {
        read_tables(file, paths, &settings);
        check_frequencies(file, settings);
        toml::table *band = file.get_as<toml::table>("band");
        resolve_preset(file, Bands::load(band ? std::move(*band) : toml::table()), &settings.spectrum);
        if (!file.contains("take"))
            throw std::invalid_argument("[take] is needed, with its port or beside [server]");
        settings.complete();
        if (settings.server.given)
            check_with_server(file, settings);
        else
            check_without_server(file, settings);
    } catch (const Refused &refused) {
        throw std::runtime_error(refused.located(last));
    } catch (const std::invalid_argument &e) {
        throw std::runtime_error(last + ": " + e.what());
    }
    return settings;
}

}  // namespace record
