/*
 * merge.h: the settings files read and merged in order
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
 * The settings files given with -c, several merged in order (ARCH-121): a
 * later file's key replaces the earlier value of that key, an array is
 * replaced whole, a member of [band] or [downmix] is replaced whole, and a
 * table both files have is merged key by key. Each value keeps its source,
 * its file and line, which a refusal names: toml++ keeps a node's source
 * when it is moved and drops it when it is copied, so a file's nodes are
 * moved into the merged table, never copied. The Python library merges
 * alike (host/zesdr_client/tomlfiles.py). A file is named by its path, or a
 * shipped take by its name alone: a name without a / that names no file is
 * the shipped directory's file of that name (util/common.h), as the Python
 * library finds it (host/zesdr_client/settings.py).
 */

#ifndef __ZESDR_PLAY_SETTINGS_MERGE_H__
#define __ZESDR_PLAY_SETTINGS_MERGE_H__

#include <string>
#include <vector>

#include <toml++/toml.hpp>

namespace record {

// The settings file `name` names: `name` itself, or, for a name without a
// / that names nothing here, the shipped directory's file of that name
// where there is one. An empty name, and one that names a directory here,
// are taken as given, which reading refuses.
std::string settings_file(const std::string &name);

// The TOML file at `path`. Throws std::runtime_error "PATH:LINE: why" for a
// mistake of TOML's syntax, or "PATH: why" for a directory or a file that
// cannot be read.
toml::table read_toml_file(const std::string &path);

// `later` merged into `merged` by the rules above, its nodes moved.
void merge_toml(toml::table &merged, toml::table &&later);

// The files `paths` read and merged in their order; an empty table for
// none. Throws as read_toml_file().
toml::table read_settings_files(const std::vector<std::string> &paths);

}  // namespace record

#endif /* __ZESDR_PLAY_SETTINGS_MERGE_H__ */
