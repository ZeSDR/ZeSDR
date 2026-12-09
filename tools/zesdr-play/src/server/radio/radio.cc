/*
 * radio.cc: the radio set up from [radio]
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

#include "server/radio/radio.h"

#include <cmath>

namespace record {

namespace pb = zesdr::v1;

// The request rx_set or tx_set, by its direction's name.
static pb::RadioSetRequest *set_request(pb::ClientMessage *message, const char *path)
{
    return std::string(path) == "rx" ? message->mutable_rx_set() : message->mutable_tx_set();
}

// A frequency setting of the direction `path`, `hz` in Hz; 0: not given.
static void set_hz(Lease &lease, const char *path, pb::Setting setting, double hz, const std::atomic<bool> &stop)
{
    if (!hz)
        return;
    pb::ClientMessage message;
    pb::RadioSetRequest *set = set_request(&message, path);
    set->set_setting(setting);
    set->set_hz(static_cast<uint64_t>(hz));
    lease.request(message, &stop);
}

// The gain of the direction `path`: one value on every channel, or one per
// channel of the mode, each with its channel (`channels`, in turn).
static void set_gain(Lease &lease, const char *path, const std::vector<double> &gain,
                     const std::vector<unsigned> &channels, const std::atomic<bool> &stop)
{
    for (size_t k = 0; k < gain.size(); ++k) {
        pb::ClientMessage message;
        pb::RadioSetRequest *set = set_request(&message, path);
        set->set_setting(pb::SETTING_GAIN);
        set->set_gain_mdb(static_cast<int32_t>(std::lround(gain[k] * kGainMdbPerDb)));
        if (gain.size() > 1)
            set->set_channel(channels[k]);
        lease.request(message, &stop);
    }
}

// The channels a direction's gains are given for: both in 2R2T, the
// direction's own in 1R1T.
static std::vector<unsigned> channels_of(const RadioSettings &radio, const PathSettings &path)
{
    if (radio.mode == kMode2r2t)
        return {1, 2};
    return {path.channel};
}

std::string set_up_radio(Lease &lease, const RadioSettings &radio, const std::atomic<bool> &stop)
{
    // The chip set up anew in its mode, then tuned (Radio.init).
    pb::ClientMessage init;
    const bool one = radio.mode == kMode1r1t;
    init.mutable_init()->set_mode(one ? pb::MODE_1R1T : pb::MODE_2R2T);
    if (one) {
        init.mutable_init()->set_rx_channel(radio.rx.channel);
        init.mutable_init()->set_tx_channel(radio.tx.channel);
    }
    lease.request(init, &stop);
    pb::ClientMessage tune;
    tune.mutable_tune();
    lease.request(tune, &stop);

    // Receive's settings, the rate first, then transmit's.
    set_hz(lease, "rx", pb::SETTING_RATE, radio.rate, stop);
    set_hz(lease, "rx", pb::SETTING_LO, radio.rx.lo, stop);
    set_hz(lease, "rx", pb::SETTING_BANDWIDTH, radio.rx.bandwidth, stop);
    set_gain(lease, "rx", radio.rx.gain, channels_of(radio, radio.rx), stop);
    set_hz(lease, "tx", pb::SETTING_LO, radio.tx.lo, stop);
    set_hz(lease, "tx", pb::SETTING_BANDWIDTH, radio.tx.bandwidth, stop);
    set_gain(lease, "tx", radio.tx.gain, channels_of(radio, radio.tx), stop);
    return one ? radio.mode + ", RX" + std::to_string(radio.rx.channel) + " and TX" + std::to_string(radio.tx.channel)
               : radio.mode;
}

}  // namespace record
