/*
 * json.cc: the recorder's one JSON writer, for PREFIX.json and SigMF's files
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

#include "metadata/json.h"

#include <cstdio>

#include "util/common.h"

namespace record {

// `text` as a JSON string, quotes included: a quote and a backslash
// escaped, the control characters by their short forms or as \u00XX
// (RFC 8259, section 7). Every other byte as it is.
static std::string quoted(const std::string &text)
{
    std::string out = "\"";
    for (const char c : text) {
        switch (c) {
        case '"':  out += "\\\""; break;
        case '\\': out += "\\\\"; break;
        case '\b': out += "\\b"; break;
        case '\f': out += "\\f"; break;
        case '\n': out += "\\n"; break;
        case '\r': out += "\\r"; break;
        case '\t': out += "\\t"; break;
        default:
            if (static_cast<unsigned char>(c) < 0x20) {
                char code[8];
                snprintf(code, sizeof code, "\\u%04x", static_cast<unsigned char>(c));
                out += code;
            } else {
                out += c;
            }
        }
    }
    return out + "\"";
}

Json::Json() : out_("{"), closing_("}"), empty_(true) {}

// A new line for the next member at the innermost level's indent, behind a
// comma when one came before it, and its key.
void Json::member(const char *key)
{
    out_ += empty_ ? "\n" : ",\n";
    out_ += std::string(closing_.size(), ' ');
    if (key)
        out_ += quoted(key) + ": ";
    empty_ = false;
}

void Json::open(const char *key, char opening, char closing)
{
    member(key);
    out_ += opening;
    closing_ += closing;
    empty_ = true;
}

void Json::object(const char *key) { open(key, '{', '}'); }

void Json::array(const char *key) { open(key, '[', ']'); }

// An empty level closes on its own line's end ([]); one with members on a
// line of its own, at its opening's indent.
void Json::close()
{
    const char closing = closing_.back();
    closing_.pop_back();
    if (!empty_)
        out_ += "\n" + std::string(closing_.size(), ' ');
    out_ += closing;
    empty_ = false;
}

void Json::text(const char *key, const std::string &value)
{
    member(key);
    out_ += quoted(value);
}

void Json::integer(const char *key, uint64_t value)
{
    member(key);
    out_ += std::to_string(value);
}

void Json::number(const char *key, double value, int decimals)
{
    char text[64];
    snprintf(text, sizeof text, "%.*f", decimals, value);
    member(key);
    out_ += text;
}

void Json::flag(const char *key, bool value)
{
    member(key);
    out_ += value ? "true" : "false";
}

void Json::null(const char *key)
{
    member(key);
    out_ += "null";
}

std::string Json::document()
{
    close();
    return out_ + "\n";
}

void Json::save(const std::string &path)
{
    const std::string text = document();
    FILE *out = fopen(path.c_str(), "wx");          // x: never an existing file
    if (!out)
        system_error(path);
    const bool written = fputs(text.c_str(), out) != EOF;
    if (fclose(out) != 0 || !written)
        system_error(path);
}

}  // namespace record
