/*
 * json.h: the recorder's one JSON writer, for PREFIX.json and SigMF's files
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
 * A document written member by member, in the order of the calls: one
 * member a line, each level indented by one space more. Every string is
 * escaped as RFC 8259 asks: a quote, a backslash and every control
 * character, so that a file name the user chose (`out`) reads back as it
 * is. C++ has no JSON writer of its own; Boost.JSON, which reads a
 * recording's description to play it (play/file/sc16.h), writes a
 * document on one line and a number with every digit, where the
 * descriptions have a member a line and a number its places.
 */

#ifndef __ZESDR_PLAY_METADATA_JSON_H__
#define __ZESDR_PLAY_METADATA_JSON_H__

#include <cstdint>
#include <string>

namespace record {

class Json {
  public:
    Json();                                         // the document's object opened

    // An object opened: the member `key`'s value, or without a key the
    // next element of the array that is open.
    void object(const char *key = nullptr);

    // An array opened: the member `key`'s value.
    void array(const char *key);

    // The innermost object or array closed.
    void close();

    // A member `key` (or without a key an array's element) and its value:
    // a string, a whole number, a number with `decimals` places, true or
    // false, or null.
    void text(const char *key, const std::string &value);
    void integer(const char *key, uint64_t value);
    void number(const char *key, double value, int decimals);
    void flag(const char *key, bool value);
    void null(const char *key);                     // a value that is not known

    // The document, its object closed, into a new file `path`; throws when
    // the file exists or cannot be written.
    void save(const std::string &path);

    // The document, its object closed, as text ending in a new line.
    std::string document();

  private:
    void member(const char *key);
    void open(const char *key, char opening, char closing);

    std::string out_;                               // the text so far
    std::string closing_;                           // what closes each level open, the innermost last
    bool empty_;                                    // the innermost level has no member yet
};

}  // namespace record

#endif /* __ZESDR_PLAY_METADATA_JSON_H__ */
