/*
 * sigmf.h: a SigMF metadata file for one recorded file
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
 * With `sigmf`, beside each data file a .sigmf-meta (SigMF, the Signal
 * Metadata Format, version kSigmfVersion: sigmf.org) that describes it. The
 * data file keeps its name: SigMF's non-conforming dataset, the metadata
 * naming its file in core:dataset. Global: the datatype (ci16_le: complex
 * 16-bit integers, little-endian), the file's sample rate, its channels
 * (more than one interleaved, `multiplex`), the hardware, the recorder and a
 * description. One capture from sample 0: its time (UTC) and, when it is
 * known and one for the whole file, its centre frequency; a file of
 * several channels at different centres names them in its description; its
global index, the board's sample counter at sample 0 in the file's samples
(first_counter x interpolation / decimation), the file's place in time. One
 * annotation for each stretch of lost packets, written as zeros: its first
 * sample and its length in this file.
 */

#ifndef __ZESDR_PLAY_METADATA_SIGMF_H__
#define __ZESDR_PLAY_METADATA_SIGMF_H__

#include <cstdint>
#include <string>
#include <vector>

namespace record {

const char kSigmfVersion[] = "1.2.6";

// A stretch of a file written as zeros for packets that did not come.
struct Gap {
    uint64_t start;                 // its first sample in the file
    uint64_t count;                 // its samples
};

struct SigmfFile {
    std::string dataset;            // the data file's name, beside the metadata
    double sample_rate;             // the file's samples a second, each channel
    size_t channels;
    std::string datetime;           // UTC, ISO 8601 with Z: the first sample's
    double frequency;               // the centre in Hz; 0: not known or not one
    uint64_t global_index;          // sample 0's index in the board's stream, at the file's rate
    std::string hardware;
    std::string description;
    std::vector<Gap> gaps;
};

// Writes `path`, a new file; throws when it exists or cannot be written.
void write_sigmf(const std::string &path, const SigmfFile &file);

}  // namespace record

#endif /* __ZESDR_PLAY_METADATA_SIGMF_H__ */
