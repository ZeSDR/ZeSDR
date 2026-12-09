/*
 * sc16.cc: a recording's description read, its data file's streams checked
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

#include "play/file/sc16.h"

#include <boost/json/src.hpp>

#include <fstream>
#include <iterator>
#include <stdexcept>
#include <vector>

#include "iq_format.h"
#include "util/config.h"

namespace record {

namespace json = boost::json;

// The descriptions' ending, the separator of a
// stream's name in a data file's, and the plain stream's source.
const char kJsonExtension[] = ".json";
const char kNameSeparator = '-';
const char kStreamSource[] = "stream";
// A description is a few KiB; one larger is refused unread.
const size_t kDescriptionSizeMax = 1 << 20;

// The descriptions that may name `path`: PREFIX.json for PREFIX.sc16, and
// for PREFIX-NAME.sc16 PREFIX.json too.
static std::vector<std::string> candidates(const std::string &path)
{
    const std::string prefix = path.substr(0, path.size() - (sizeof kSc16Ending - 1));
    std::vector<std::string> out(1, prefix + kJsonExtension);
    const size_t slash = prefix.rfind('/');
    const size_t dash = prefix.rfind(kNameSeparator);
    if (dash != std::string::npos && (slash == std::string::npos || dash > slash))
        out.push_back(prefix.substr(0, dash) + kJsonExtension);
    return out;
}

// The description at `path` parsed; null when there is none.
static json::value parsed(const std::string &path)
{
    std::ifstream file(path, std::ios::binary);
    if (!file)
        return nullptr;
    std::string text;
    text.resize(kDescriptionSizeMax + 1);
    file.read(&text[0], static_cast<std::streamsize>(text.size()));
    text.resize(static_cast<size_t>(file.gcount()));
    if (text.size() > kDescriptionSizeMax)
        throw std::invalid_argument(path + " is larger than a description");
    boost::system::error_code error;
    json::value value = json::parse(text, error);
    if (error || !value.is_object())
        throw std::invalid_argument(path + " is no description of a recording: " +
                                    (error ? error.message() : "not a JSON object"));
    return value;
}

// A whole positive number of `stream` under `key`, as a description
// writes it: an integer, or a number with no fraction (a rate).
static double whole_number(const json::object &stream, const char *key, const std::string &where)
{
    const json::value *value = stream.if_contains(key);
    double number = 0;
    if (value && value->is_int64())
        number = static_cast<double>(value->get_int64());
    else if (value && value->is_uint64())
        number = static_cast<double>(value->get_uint64());
    else if (value && value->is_double())
        number = value->get_double();
    if (!(number >= 1 && number <= kWholeHzMax && number == static_cast<double>(static_cast<uint64_t>(number))))
        throw std::invalid_argument(where + ": its stream's " + key + " is no whole number from 1");
    return number;
}

// The streams of the description `value` whose file is `name`, in their
// order in it (channel_index); the description's path is `where`.
static std::vector<const json::object *> streams_of(const json::value &value, const std::string &name,
                                                    const std::string &where)
{
    std::vector<const json::object *> found(IQ_CHANNELS_MAX, nullptr);
    size_t count = 0;
    const json::value *streams = value.as_object().if_contains("streams");
    if (!streams || !streams->is_array())
        return {};
    for (const json::value &each : streams->get_array()) {
        // A stream of this file, at its place among the file's channels.
        const json::object *stream = each.if_object();
        const json::value *file = stream ? stream->if_contains("file") : nullptr;
        if (!file || !file->is_string() || file->get_string() != name)
            continue;
        const json::value *index = stream->if_contains("channel_index");
        const int64_t place = index ? (index->is_int64() ? index->get_int64() : -1) : 0;
        if (place < 0 || place >= IQ_CHANNELS_MAX || found[place])
            throw std::invalid_argument(where + " names more than " + std::to_string(IQ_CHANNELS_MAX) +
                                        " streams of the file, or one at no place a file has");
        found[place] = stream;
        ++count;
    }
    found.resize(count);
    for (const json::object *stream : found)
        if (!stream)
            throw std::invalid_argument(where + " leaves a place of the file without a stream");
    return found;
}

Sc16Data read_sc16(const std::string &path)
{
    // The description that names the file.
    const std::string name = path.substr(path.rfind('/') + 1);
    for (const std::string &where : candidates(path)) {
        const json::value value = parsed(where);
        if (value.is_null())
            continue;
        const std::vector<const json::object *> streams = streams_of(value, name, where);
        if (streams.empty())
            continue;

        // A recording of the IQ stream, its streams as they came.
        const json::value *source = value.as_object().if_contains("source");
        if (!source || !source->is_string() || source->get_string() != kStreamSource)
            throw std::invalid_argument(where + " describes no recording of the IQ stream: only those are played");
        Sc16Data data = {where, static_cast<unsigned>(streams.size()), 0, 0};
        for (const json::object *stream : streams) {
            if (whole_number(*stream, "decimation", where) != 1 || whole_number(*stream, "interpolated", where) != 1)
                throw std::invalid_argument(where + ": a stream of the file is decimated or interpolated");
            const double rate = whole_number(*stream, "rate", where);
            const double sets = whole_number(*stream, "samples", where);
            if ((data.rate && rate != data.rate) || (data.sets && sets != data.sets))
                throw std::invalid_argument(where + ": the file's streams differ in their rate or length");
            data.rate = rate;
            data.sets = static_cast<uint64_t>(sets);
        }
        return data;
    }
    throw std::invalid_argument("has no description beside it that names it (PREFIX.json of its take)");
}

}  // namespace record
