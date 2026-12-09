/*
 * reader.h: the settings file read, its tables and keys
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
 * The settings files read (ARCH-121): TOML files given with -c, merged in
 * order (merge.h), their tables [take], [record], [server], [radio],
 * [downmix], [spectrum], [play] and [waterfall] (settings.h), each key in its
 * type and range (value.h); [band] the bands' (server/radio/bands.h); a table
 * or a key no tool has is refused, naming it, its file and its line. Settings
 * without [take] are refused, and without [server] those without [take] port,
 * or with a table or a key that only the server's client sets ([radio],
 * [downmix], [spectrum], [play], [record] source and channels). With [server],
 * the source and its table go together, the gains fit the mode, [spectrum]
 * preset names a band and the scan's plan can be met.
 */

#ifndef __ZESDR_PLAY_SETTINGS_READER_H__
#define __ZESDR_PLAY_SETTINGS_READER_H__

#include <string>
#include <vector>

#include <toml++/toml.hpp>

#include "settings/settings.h"

namespace record {

// The settings of the files at `paths`, one at least, merged in order
// (merge.h), completed (Settings::complete()). Throws std::runtime_error,
// its message "PATH:LINE: why" of the file that gave the value, or "PATH:
// why" for what has no line (a file that cannot be read, a table or key
// that is needed, named after the last file).
Settings read_settings(const std::vector<std::string> &paths);

// The merged settings' tables `file` each some tool's (ARCH-121): a key
// outside a table, or a table no tool has, throws a Refused (value.h).
void check_tables(const toml::table &file);

}  // namespace record

#endif /* __ZESDR_PLAY_SETTINGS_READER_H__ */
