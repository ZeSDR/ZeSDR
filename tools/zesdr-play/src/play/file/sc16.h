/*
 * sc16.h: a recording of the tool's own, read by its JSON description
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
 * A recording that zesdr-play made of the IQ stream, to be played as it was
 * recorded: PREFIX-rx1.sc16 or PREFIX-rx2.sc16, a stream each, or
 * PREFIX.sc16, both interleaved (multiplex), and PREFIX.json beside them,
 * which names each file among its streams (metadata/description.h). The
 * description gives the rate, the channels and the sets; the data file must
 * hold exactly those sets. A 12-bit sample is 8 times its value in the file
 * (the recorder's widening, layout/stream_layout.h). The description is
 * read with Boost.JSON, from the system's Boost, header-only.
 */

#ifndef __ZESDR_PLAY_PLAY_FILE_SC16_H__
#define __ZESDR_PLAY_PLAY_FILE_SC16_H__

#include <cstdint>
#include <string>

namespace record {

// A recording's data file's ending, which tells its kind.
const char kSc16Ending[] = ".sc16";

// What a recording's description says of one of its data files.
struct Sc16Data {
    std::string description;        // the description's path
    unsigned channels;              // IQ channels in the file, 1 or 2
    double rate;                    // sets a second
    uint64_t sets;                  // sets in the file
};

// The description of the data file `path` (….sc16): PREFIX.json for
// PREFIX.sc16, else for PREFIX-NAME.sc16, the first of the two that names
// the file. Throws std::invalid_argument with what is wrong: no
// description names it, one that is no JSON or larger than a description
// is, a recording of the downmixers, a stream decimated or interpolated, a
// file of more than two streams, streams of different rates or lengths, or
// a rate or a length that is no whole positive number.
Sc16Data read_sc16(const std::string &path);

}  // namespace record

#endif /* __ZESDR_PLAY_PLAY_FILE_SC16_H__ */
