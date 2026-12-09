/*
 * bands.cc: the bands the tools on a computer know by name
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
 * The layers, the checks and their words: bands.h.
 */

#include "server/radio/bands.h"

#include <algorithm>
#include <cmath>
#include <filesystem>
#include <regex>
#include <sstream>
#include <stdexcept>
#include <system_error>

#include "metadata/json.h"
#include "settings/merge.h"
#include "settings/value.h"
#include "util/common.h"
#include "zesdr_constants.h"

namespace record {

const char *const kBandsKeys[] = {"bands", "start", "stop", "text"};

std::string shipped_bands_file()
{
    return shipped_directory() + "/" + ZESDR_BANDS_FILE;
}

std::string user_bands_file()
{
    return home_directory() + "/" + ZESDR_CONFIG_DIRECTORY + "/" + ZESDR_BANDS_FILE;
}

// The [band] table of the bands file `path`, which holds [band] tables
// alone; a Refused for a key outside a table or another table.
static toml::table bands_of(const std::string &path)
{
    toml::table file = read_toml_file(path);
    for (auto &&entry : file) {
        const std::string name(entry.first.str());
        if (!entry.second.is_table())
            throw Refused(entry.second.source(), "a key outside a table: " + name);
        if (name != "band")
            throw Refused(entry.second.source(), "a bands file holds [band] tables alone, not [" + name + "]");
    }
    toml::table *bands = file.get_as<toml::table>("band");
    return bands ? std::move(*bands) : toml::table();
}

Bands Bands::load(toml::table &&settings)
{
    // The layers, merged: a later band replaces an earlier one of its name.
    toml::table merged;
    const std::string user = user_bands_file();
    try {
        merged.insert_or_assign("band", bands_of(shipped_bands_file()));
        std::error_code error;
        const bool user_has_bands = std::filesystem::exists(user, error);
        if (error)
            throw std::runtime_error(user + ": " + error.message());
        if (user_has_bands)
            merge_toml(merged, toml::table{{"band", bands_of(user)}});
        merge_toml(merged, toml::table{{"band", std::move(settings)}});

        // Every band checked.
        return Bands(std::move(*merged.get_as<toml::table>("band")));
    } catch (const Refused &refused) {
        throw std::runtime_error(refused.located(user));
    }
}

Bands::Bands(toml::table &&bands) : bands_(std::move(bands))
{
    // Each band on its own, then the names its members give, then each
    // band's blocks, walked once and kept, for a cycle and an overlap.
    const std::vector<std::string> all = names();
    for (const std::string &name : all)
        check(name);
    for (const std::string &name : all)
        members_known(name);
    for (const std::string &name : all)
        overlaps(name, walk(name, {name}));
}

std::vector<std::string> Bands::names() const
{
    std::vector<std::string> all;
    for (auto &&entry : bands_)
        all.emplace_back(entry.first.str());
    std::sort(all.begin(), all.end());
    return all;
}

bool Bands::has(const std::string &name) const
{
    return bands_.contains(name);
}

const toml::table &Bands::band(const std::string &name) const
{
    return *bands_.get_as<toml::table>(name);
}

void Bands::check(const std::string &name) const
{
    // Its name and its keys.
    const toml::node &node = *bands_.get(name);
    const std::string key = "[band." + name + "]";
    if (!std::regex_match(name, std::regex(ZESDR_BAND_NAME_PATTERN)))
        throw Refused(node.source(), key + ": a band's name is lower-case words or digits joined by -");
    const toml::table *table = node.as_table();
    if (!table)
        throw Refused(node.source(), key + " is no table");
    for (auto &&entry : *table) {
        const std::string found(entry.first.str());
        if (std::find(std::begin(kBandsKeys), std::end(kBandsKeys), found) == std::end(kBandsKeys))
            throw Refused(node.source(), key + " has no key " + found);
    }

    // Its text, then a range or bands, one of them.
    const toml::value<std::string> *text = table->get_as<std::string>("text");
    if (!text || text->get().empty())
        throw Refused(node.source(), key + " needs its text");
    const bool ranged = table->contains("start") || table->contains("stop");
    if (ranged == table->contains("bands"))
        throw Refused(node.source(), key + " takes a range, start and stop, or bands, one of them");
    if (ranged) {
        check_range(name);
        return;
    }
    const toml::array *members = table->get_as<toml::array>("bands");
    if (!members || members->empty() || !members->is_homogeneous<std::string>())
        throw Refused(node.source(), key + " bands takes an array of band names");
}

void Bands::check_range(const std::string &name) const
{
    // Both, each whole Hz above 0, the start below the stop.
    const toml::table &table = band(name);
    const std::string key = "[band." + name + "]";
    double value[2];
    const char *const ends[] = {"start", "stop"};
    for (int k = 0; k < 2; ++k) {
        const toml::node *end = table.get(ends[k]);
        const std::string takes = key + " " + ends[k] + " takes whole Hz above 0, not ";
        if (!end)
            throw Refused(table.source(), key + " takes start and stop together");
        if (!end->is_integer() && !end->is_floating_point())
            throw Refused(table.source(), takes + shown_kind(*end));

        // An integer judged as it is, before a double could round it; one
        // beyond what a double holds shown as the Python library shows it.
        if (end->is_integer()) {
            const int64_t whole = end->as_integer()->get();
            if (whole <= 0 || whole > static_cast<int64_t>(kWholeHzMax)) {
                std::ostringstream text;
                text << static_cast<double>(whole);
                throw Refused(table.source(), takes + (whole <= 0 ? shown(static_cast<double>(whole)) : text.str()));
            }
        }

        // Every value whole Hz in its range, a NaN refused (no fast-math:
        // the Makefile).
        value[k] = end->is_integer() ? static_cast<double>(end->as_integer()->get()) : end->as_floating_point()->get();
        if (!(value[k] > 0 && value[k] <= kWholeHzMax) || std::floor(value[k]) != value[k])
            throw Refused(table.source(), takes + shown(value[k]));
    }
    if (value[0] >= value[1])
        throw Refused(table.source(), key + ": " + shown(value[0]) + " to " + shown(value[1]) +
                                          " Hz is no range: its start must lie below its stop");
}

void Bands::members_known(const std::string &name) const
{
    // Each member named, a band of some layer.
    if (const toml::array *members = band(name).get_as<toml::array>("bands"))
        for (const toml::node &member : *members)
            if (!has(*member.value<std::string>()))
                throw Refused(band(name).source(), "[band." + name + "]: no band " + *member.value<std::string>());
}

std::vector<BandBlock> Bands::walk(const std::string &name, const std::vector<std::string> &path) const
{
    // A band walked before; one with a range, one block.
    const auto known = walked_.find(name);
    if (known != walked_.end())
        return known->second;
    const toml::table &table = band(name);
    const toml::array *members = table.get_as<toml::array>("bands");
    if (!members) {
        const auto hz = [&table](const char *end) {
            const toml::node &value = *table.get(end);
            return static_cast<uint64_t>(value.is_integer() ? value.as_integer()->get()
                                                            : value.as_floating_point()->get());
        };
        return {{name, table.get_as<std::string>("text")->get(), hz("start"), hz("stop")}};
    }

    // A virtual band: its members' blocks in order, each once; a member on
    // the path a cycle, refused at the band that names it.
    if (path.size() > ZESDR_BAND_DEPTH_MAX)
        throw Refused(table.source(),
                      "[band." + name + "]: bands named more than " + std::to_string(ZESDR_BAND_DEPTH_MAX) + " deep");
    std::vector<BandBlock> blocks;
    for (const toml::node &node : *members) {
        const std::string member = *node.value<std::string>();
        std::vector<std::string> deeper = path;
        deeper.push_back(member);
        if (std::find(path.begin(), path.end(), member) != path.end()) {
            std::string cycle;
            for (const std::string &step : deeper)
                cycle += (cycle.empty() ? "" : " -> ") + step;
            throw Refused(table.source(), "[band." + name + "]: a cycle: " + cycle);
        }
        for (const BandBlock &block : walk(member, deeper))
            if (std::find(blocks.begin(), blocks.end(), block) == blocks.end())
                blocks.push_back(block);
    }
    walked_[name] = blocks;
    return blocks;
}

void Bands::overlaps(const std::string &name, std::vector<BandBlock> blocks) const
{
    std::stable_sort(blocks.begin(), blocks.end(), [](const BandBlock &a, const BandBlock &b) {
        return a.start != b.start ? a.start < b.start : a.stop < b.stop;
    });
    for (size_t k = 1; k < blocks.size(); ++k)
        if (blocks[k].start < blocks[k - 1].stop)
            throw Refused(band(name).source(),
                          "[band." + name + "]: " + blocks[k - 1].name + " and " + blocks[k].name + " overlap");
}

std::vector<BandBlock> Bands::blocks(const std::string &name) const
{
    return walk(name, {name});
}

std::string Bands::listing() const
{
    Json json;
    for (const std::string &name : names()) {
        const toml::table &table = band(name);
        json.object(name.c_str());
        json.text("text", table.get_as<std::string>("text")->get());
        json.text("file", table.source().path ? *table.source().path : "");
        json.array("blocks");
        for (const BandBlock &block : blocks(name)) {
            json.object();
            json.text("name", block.name);
            json.integer("start", block.start);
            json.integer("stop", block.stop);
            json.close();
        }
        json.close();
        json.close();
    }
    return json.document();
}

}  // namespace record
