/*
 * sigmf.cc: a SigMF metadata file for one recorded file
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

#include "metadata/sigmf.h"

#include "metadata/json.h"

namespace record {

void write_sigmf(const std::string &path, const SigmfFile &file)
{
    Json json;
    // Global: what the data file holds, and what made it.
    json.object("global");
    json.text("core:version", kSigmfVersion);
    json.text("core:datatype", "ci16_le");
    json.number("core:sample_rate", file.sample_rate, 1);
    json.integer("core:num_channels", file.channels);
    json.text("core:dataset", file.dataset);
    json.text("core:hw", file.hardware);
    json.text("core:recorder", "zesdr-play");
    json.text("core:description", file.description);
    json.close();
    // One capture from sample 0: its place in the board's stream, its
    // time, its centre when there is one.
    json.array("captures");
    json.object();
    json.integer("core:sample_start", 0);
    json.integer("core:global_index", file.global_index);
    json.text("core:datetime", file.datetime);
    if (file.frequency > 0)
        json.number("core:frequency", file.frequency, 1);
    json.close();
    json.close();
    // An annotation for each stretch written as zeros.
    json.array("annotations");
    for (const Gap &gap : file.gaps) {
        json.object();
        json.integer("core:sample_start", gap.start);
        json.integer("core:sample_count", gap.count);
        json.text("core:label", "lost");
        json.text("core:comment", "packets lost on the network, written as zeros");
        json.close();
    }
    json.close();
    json.save(path);
}

}  // namespace record
