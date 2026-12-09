/*
 * value.cc: one value of the settings file, in its type and range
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
 * Compiled without -ffast-math (Makefile): a NaN and an infinity must be
 * seen to be refused.
 */

#include "settings/value.h"

#include <cmath>
#include <sstream>

#include "settings/expand.h"

namespace record {

Refused::Refused(const toml::source_region &where, const std::string &why)
    : std::runtime_error(why), line_(where.begin.line), path_(where.path ? *where.path : "")
{
}

std::string Refused::located(const std::string &fallback) const
{
    const std::string &path = path_.empty() ? fallback : path_;
    return path + (line_ ? ":" + std::to_string(line_) : "") + ": " + what();
}

// `v` as the message shows it: 61440000, -1, nan.
std::string shown(double v)
{
    // A whole number in full, as a frequency is written; any other as the
    // stream writes it.
    if (std::isfinite(v) && std::floor(v) == v && std::fabs(v) <= kWholeHzMax)
        return std::to_string(static_cast<int64_t>(v));
    std::ostringstream text;
    text << v;
    return text.str();
}

// The kind of `value`, as a refusal names it: "a string".
std::string shown_kind(const toml::node &value)
{
    switch (value.type()) {
    case toml::node_type::table:
        return "a table";
    case toml::node_type::array:
        return "an array";
    case toml::node_type::string:
        return "a string";
    case toml::node_type::integer:
        return "an integer";
    case toml::node_type::floating_point:
        return "a float";
    case toml::node_type::boolean:
        return "a boolean";
    default:
        return "a date or a time";
    }
}

// A TOML integer or float as a double, refused otherwise, saying what `key`
// takes.
static double numeric(const toml::node &value, const std::string &key, const std::string &takes)
{
    if (const toml::value<int64_t> *integer = value.as_integer())
        return static_cast<double>(integer->get());
    if (const toml::value<double> *floating = value.as_floating_point())
        return floating->get();
    throw Refused(value.source(), key + " takes " + takes + ", not " + shown_kind(value));
}

int64_t whole(const toml::node &value, const std::string &key, int64_t low, int64_t high)
{
    const std::string takes = "a whole number from " + std::to_string(low) + " to " + std::to_string(high);

    // An integer: a float, even 16.0, is not taken.
    const toml::value<int64_t> *integer = value.as_integer();
    if (!integer)
        throw Refused(value.source(), key + " takes " + takes + ", not " + shown_kind(value));

    // Within its range.
    const int64_t v = integer->get();
    if (v < low || v > high)
        throw Refused(value.source(), key + " takes " + takes + ", not " + std::to_string(v));
    return v;
}

double number(const toml::node &value, const std::string &key)
{
    const std::string takes = "a number from 0";
    const double v = numeric(value, key, takes);
    if (!std::isfinite(v) || v < 0)
        throw Refused(value.source(), key + " takes " + takes + ", not " + shown(v));
    return v;
}

double hz(const toml::node &value, const std::string &key, double low, double high)
{
    const std::string takes = "whole Hz from " + shown(low) + (high < kWholeHzMax ? " to " + shown(high) : "");
    const double v = numeric(value, key, takes);
    if (!std::isfinite(v) || v < low || v > high || std::floor(v) != v)
        throw Refused(value.source(), key + " takes " + takes + ", not " + shown(v));
    return v;
}

double signed_hz(const toml::node &value, const std::string &key)
{
    const std::string takes = "whole Hz";
    const double v = numeric(value, key, takes);
    if (!std::isfinite(v) || std::fabs(v) > kWholeHzMax || std::floor(v) != v)
        throw Refused(value.source(), key + " takes " + takes + ", not " + shown(v));
    return v;
}

double signed_number(const toml::node &value, const std::string &key)
{
    const std::string takes = "a number";
    const double v = numeric(value, key, takes);
    if (!std::isfinite(v))
        throw Refused(value.source(), key + " takes " + takes + ", not " + shown(v));
    return v;
}

bool flag(const toml::node &value, const std::string &key)
{
    const toml::value<bool> *boolean = value.as_boolean();
    if (!boolean)
        throw Refused(value.source(), key + " takes true or false, not " + shown_kind(value));
    return boolean->get();
}

std::string text(const toml::node &value, const std::string &key)
{
    // A string, as TOML has it.
    const toml::value<std::string> *string = value.as_string();
    if (!string)
        throw Refused(value.source(), key + " takes a string, not " + shown_kind(value));

    // Its ${NAME} and $$ expanded.
    try {
        return expand(string->get());
    } catch (const std::invalid_argument &e) {
        throw Refused(value.source(), key + ": " + e.what());
    }
}

std::string word(const toml::node &value, const std::string &key, const std::vector<std::string> &words)
{
    // The words, as a refusal lists them.
    std::string all;
    for (const std::string &w : words)
        all += (all.empty() ? "\"" : ", \"") + w + "\"";

    // A string, and one of them.
    const toml::value<std::string> *string = value.as_string();
    if (!string)
        throw Refused(value.source(), key + " takes one of " + all + ", not " + shown_kind(value));
    for (const std::string &w : words)
        if (string->get() == w)
            return w;
    throw Refused(value.source(), key + " takes one of " + all + ", not \"" + string->get() + "\"");
}

}  // namespace record
