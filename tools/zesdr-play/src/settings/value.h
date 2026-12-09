/*
 * value.h: one value of the settings file, in its type and range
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
 * One value of the settings file, read as the type its key asks for and
 * checked against the key's range: a whole number, a number, a frequency in
 * whole Hz (from a low end, or of either sign), a number of either sign, a
 * flag, a string with its ${NAME} expanded (expand.h), one of a few words. A
 * number is never taken from a string, so "${GAIN}" is refused where a
 * number is asked; a number is finite. What is refused is thrown as a
 * Refused, with the value's line in the file and the key named
 * ("[take] port").
 */

#ifndef __ZESDR_PLAY_SETTINGS_VALUE_H__
#define __ZESDR_PLAY_SETTINGS_VALUE_H__

#include <cstdint>
#include <stdexcept>
#include <string>
#include <vector>

#include <toml++/toml.hpp>

#include "util/config.h"

namespace record {

// A value, a key or a table of a file refused: why, its file and its line.
class Refused : public std::runtime_error {
  public:
    Refused(const toml::source_region &where, const std::string &why);

    // The line in the file, from 1; 0: none.
    unsigned line() const { return line_; }

    // "PATH:LINE: why", the file the value came from, or `fallback` where
    // its source names none; without a line "PATH: why".
    std::string located(const std::string &fallback) const;

  private:
    unsigned line_;
    std::string path_;              // the file the value came from; "": not known
};

// `v` as a refusal shows it: a whole number in full (61440000, -1), else
// as a stream writes it (1.5, nan).
std::string shown(double v);

// What kind of TOML value `value` is, as a refusal names it: "a string".
std::string shown_kind(const toml::node &value);

// A TOML integer from `low` to `high`; `key` names it in a refusal.
int64_t whole(const toml::node &value, const std::string &key, int64_t low, int64_t high);

// A TOML integer or float, finite, from 0.
double number(const toml::node &value, const std::string &key);

// A frequency or a rate in Hz: a TOML integer or float, finite, whole, from
// `low` to `high` (2.4e9 and 2400000000 alike); `high` at most
// kWholeHzMax, the largest whole number a double holds exactly.
double hz(const toml::node &value, const std::string &key, double low, double high = kWholeHzMax);

// An offset in Hz: a TOML integer or float, finite, whole, of either sign,
// within kWholeHzMax.
double signed_hz(const toml::node &value, const std::string &key);

// A TOML integer or float, finite, of either sign: a gain in dB.
double signed_number(const toml::node &value, const std::string &key);

// A TOML boolean.
bool flag(const toml::node &value, const std::string &key);

// A TOML string, ${NAME} and $$ expanded.
std::string text(const toml::node &value, const std::string &key);

// A TOML string that is one of `words`, as it is written (no ${NAME}).
std::string word(const toml::node &value, const std::string &key, const std::vector<std::string> &words);

}  // namespace record

#endif /* __ZESDR_PLAY_SETTINGS_VALUE_H__ */
