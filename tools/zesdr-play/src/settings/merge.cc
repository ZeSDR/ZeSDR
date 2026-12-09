/*
 * merge.cc: the settings files read and merged in order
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
 * The rules and why the nodes are moved: merge.h.
 */

#include "settings/merge.h"

#include <cerrno>
#include <cstdio>
#include <cstring>
#include <filesystem>
#include <stdexcept>

#include "util/common.h"

namespace record {

// The tables whose members a later file replaces whole, not key by key.
const char *const kMergeWhole[] = {"band", "downmix"};

std::string settings_file(const std::string &name)
{
    // A path, or a file of that name here, as it is named.
    if (name.empty() || name.find('/') != std::string::npos || file_exists(name))
        return name;

    // A shipped take of that name; else the name, which reading refuses,
    // also where the shipped directory cannot be found.
    try {
        const std::string shipped = shipped_directory() + "/" + name;
        return file_exists(shipped) ? shipped : name;
    } catch (const std::filesystem::filesystem_error &) {
        return name;
    }
}

toml::table read_toml_file(const std::string &path)
{
    // A directory, or a file that cannot be opened, named in the system's
    // words, as the Python library names it.
    std::error_code error;
    if (std::filesystem::is_directory(path, error))
        throw std::runtime_error(path + ": " + strerror(EISDIR));
    if (FILE *file = fopen(path.c_str(), "r"))
        fclose(file);
    else
        throw std::runtime_error(path + ": " + strerror(errno));

    // Its TOML.
    try {
        return toml::parse_file(path);
    } catch (const toml::parse_error &e) {
        const unsigned line = e.source().begin.line;
        throw std::runtime_error(path + (line ? ":" + std::to_string(line) : "") + ": " +
                                 std::string(e.description()));
    }
}

// `later` into `merged`, whose key is `parent` at `depth` below the file's
// root: a member of a kMergeWhole table, a value or an array replaces;
// a table both have is merged key by key.
static void merge_into(toml::table &merged, toml::table &&later, const std::string &parent, unsigned depth)
{
    // Whether the members here are replaced whole.
    bool whole = false;
    for (const char *name : kMergeWhole)
        whole = whole || (depth == 1 && parent == name);

    // Each key of the later file, moved in.
    for (auto &&entry : later) {
        const std::string key(entry.first.str());
        toml::table *old = merged.get_as<toml::table>(key);
        toml::table *table = entry.second.as_table();
        if (old && table && !whole) {
            merge_into(*old, std::move(*table), key, depth + 1);
            continue;
        }
        merged.insert_or_assign(entry.first, std::move(entry.second));
    }
}

void merge_toml(toml::table &merged, toml::table &&later)
{
    merge_into(merged, std::move(later), "", 0);
}

toml::table read_settings_files(const std::vector<std::string> &paths)
{
    toml::table merged;
    for (const std::string &path : paths)
        merge_toml(merged, read_toml_file(path));
    return merged;
}

}  // namespace record
