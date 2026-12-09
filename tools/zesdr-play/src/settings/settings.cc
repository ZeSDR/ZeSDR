/*
 * settings.cc: the settings' defaults, and what follows from them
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

#include "settings/settings.h"

#include "util/common.h"
#include "util/config.h"

namespace record {

TakeSettings::TakeSettings()
    : port(0), bind(kDefaultBind), seconds(0), idle(kDefaultIdleSeconds), mbit(0), silent(false), plain(false)
{
}

RecordSettings::RecordSettings()
    : rate(0), buffer_mib(kDefaultSocketMiB), ring_mib(kDefaultRingMiB), file_buffer_mib(kDefaultFileBufferMiB),
      common_rate(false), multiplex(false), sigmf(false), channels(0), given(false)
{
}

PlaySettings::PlaySettings() : given(false), channels(0), lead(kDefaultPlayLead), repeat(kDefaultPlayRepeat)
{
}

SpectrumSettings::SpectrumSettings() : given(false), dwell(0), delay(kDefaultSpectrumDelay), scan_wait(0)
{
}

void Settings::complete()
{
    // One file, one rate.
    if (record.multiplex)
        record.common_rate = true;

    // The record's rate, the radio's where the file sets that and not this.
    if (!record.rate)
        record.rate = radio.rate;

    // The source the server starts: the IQ stream unless the file names
    // another, and none where the take only plays.
    if (server.given && records() && record.source.empty())
        record.source = kSourceIq;

    // Transmit's channels: both in 2R2T, its one channel in 1R1T.
    if (play.given && !play.channels)
        play.channels = radio.mode == kMode1r1t ? 1u << (radio.tx.channel - 1) : (1u << radio.channels()) - 1;

    // The default prefix, made when the take is set up.
    if (take.out.empty())
        take.out = std::string(kDefaultDirectory) + file_stamp_now();
}

}  // namespace record
