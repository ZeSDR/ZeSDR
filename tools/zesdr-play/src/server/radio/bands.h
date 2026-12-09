/*
 * bands.h: the bands the tools on a computer know by name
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
 * The named bands (REQ-HOST-007, ARCH-120), as the Python library reads
 * them (host/zesdr_client/bands.py) and in the same words, the two held
 * alike by one set of test cases: a table
 * [band.<name>] each, its text and either a range, start and stop in whole
 * Hz, scanned as one block, or bands, the names of the bands it is made
 * of, recursively. Three layers, a later band replacing an earlier one of
 * its name: the shipped file, <prefix>/share/zesdr/bands.toml, the prefix
 * the parent of this binary's directory (.venv, or the build's directory);
 * the user's, ~/.config/zesdr/bands.toml, beside the file of pins; and the
 * settings files' [band] tables. Every band is checked when the layers are
 * read: a key it does not have, a range and bands together or neither, a
 * frequency that is no whole Hz above 0, a start not below its stop, a
 * name no band has, a cycle, two blocks of one band that overlap, each
 * refused at the band's table's line.
 */

#ifndef __ZESDR_PLAY_SERVER_RADIO_BANDS_H__
#define __ZESDR_PLAY_SERVER_RADIO_BANDS_H__

#include <cstdint>
#include <map>
#include <string>
#include <vector>

#include <toml++/toml.hpp>

namespace record {

// A range scanned as one: its band's name and text, its start and stop in
// Hz.
struct BandBlock {
    std::string name, text;
    uint64_t start, stop;

    bool operator==(const BandBlock &other) const
    {
        return name == other.name && text == other.text && start == other.start && stop == other.stop;
    }
};

class Bands {
  public:
    // The bands of the shipped file, the user's where it exists, and
    // `settings`, the settings files' merged [band] table (merge.h), in that
    // order, every band checked. Throws std::runtime_error "PATH:LINE: why"
    // for a file that cannot be read, a bands file with another table than
    // [band], or a band refused.
    static Bands load(toml::table &&settings);

    std::vector<std::string> names() const;          // in order
    bool has(const std::string &name) const;

    // The band `name`'s blocks, in order, each once; has(name) first.
    std::vector<BandBlock> blocks(const std::string &name) const;

    // Every band, by name: its text, its file and its blocks, as JSON, as
    // --list-presets prints it.
    std::string listing() const;

  private:
    // The bands of `bands`, [band] of every layer merged; every band
    // checked: each on its own, then its members' names, then its blocks
    // for a cycle and an overlap. Throws a Refused for the first band
    // refused, the bands in name order.
    explicit Bands(toml::table &&bands);

    // The band `name`'s table; has(name) and check(name) first.
    const toml::table &band(const std::string &name) const;

    // The band `name` on its own: its name, its keys, its text, a range or
    // bands, one of them. Throws a Refused at its table.
    void check(const std::string &name) const;

    // The band `name`'s start and stop: both, whole Hz above 0, the start
    // below the stop. Throws a Refused at its table.
    void check_range(const std::string &name) const;

    // Every member of the band `name` is a band; throws a Refused if not.
    void members_known(const std::string &name) const;

    // The blocks of the band `name`, reached by `path` (the names from the
    // first band asked, `name` last), each once, kept for the next walk
    // that reaches it. Throws a Refused at the band that names a band of
    // its path (a cycle), or one deeper than ZESDR_BAND_DEPTH_MAX.
    std::vector<BandBlock> walk(const std::string &name, const std::vector<std::string> &path) const;

    // Throws a Refused at the band `name` when two of its `blocks` overlap.
    void overlaps(const std::string &name, std::vector<BandBlock> blocks) const;

    toml::table bands_;             // [band] of every layer merged, each node with its source
    mutable std::map<std::string, std::vector<BandBlock> > walked_;   // the bands walked, by name
};

// The shipped layer's file: bands.toml in the shipped directory
// (util/common.h).
std::string shipped_bands_file();

// The user's layer's file: ~/.config/zesdr/bands.toml.
std::string user_bands_file();

}  // namespace record

#endif /* __ZESDR_PLAY_SERVER_RADIO_BANDS_H__ */
