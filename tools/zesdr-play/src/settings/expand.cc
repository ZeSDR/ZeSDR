/*
 * expand.cc: a string's ${NAME} from the environment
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

#include "settings/expand.h"

#include <cctype>
#include <cstdlib>
#include <stdexcept>

namespace record {

const char kDollar = '$';

// Whether `c` may stand in a variable's name; its first character no digit.
static bool name_character(char c, bool first)
{
    const unsigned char u = static_cast<unsigned char>(c);
    return c == '_' || std::isalpha(u) || (!first && std::isdigit(u));
}

// The variable's name at `text`[`at`], the character behind the ${; `end`
// set to the closing brace's place.
static std::string name_at(const std::string &text, size_t at, size_t *end)
{
    size_t n = at;
    while (n < text.size() && name_character(text[n], n == at))
        ++n;
    if (n == at || n >= text.size() || text[n] != '}')
        throw std::invalid_argument("a $ takes ${NAME} or $$, not " + text.substr(at - 2));
    *end = n;
    return text.substr(at, n - at);
}

std::string expand(const std::string &text)
{
    std::string out;
    for (size_t i = 0; i < text.size(); ++i) {
        // Every character but a $ as it is.
        if (text[i] != kDollar) {
            out += text[i];
            continue;
        }

        // $$: a literal $.
        const char next = i + 1 < text.size() ? text[i + 1] : '\0';
        if (next == kDollar) {
            out += kDollar;
            ++i;
            continue;
        }

        // ${NAME}: the environment's NAME, which must be set.
        if (next != '{')
            throw std::invalid_argument("a $ takes ${NAME} or $$, not " + text.substr(i));
        size_t end;
        const std::string name = name_at(text, i + 2, &end);
        const char *value = std::getenv(name.c_str());
        if (!value)
            throw std::invalid_argument("the environment's " + name + " is not set");
        out += value;
        i = end;
    }
    return out;
}

}  // namespace record
