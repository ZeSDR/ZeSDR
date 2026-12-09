/*
 * radio.h: the radio set up from [radio]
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
 * The steps of the Python library's Radio (host/zesdr_client/radio.py)
 * for the same settings, with the lease's epoch: init in the mode with its
 * channels, then tune, as every set-up needs (Radio.init); then receive's
 * rate, LO, bandwidth and gain and transmit's LO, bandwidth and gain, each
 * that the file gives, as Radio's rx and tx set them. A gain of one value
 * is set on every channel; one per channel is set channel by channel
 * (REQ-RAD-002), in thousandths of a dB. What the chip takes is the
 * server's to judge: a value it refuses ends the set-up with its reason.
 */

#ifndef __ZESDR_PLAY_SERVER_RADIO_RADIO_H__
#define __ZESDR_PLAY_SERVER_RADIO_RADIO_H__

#include <atomic>
#include <string>

#include "server/session/lease.h"
#include "settings/settings.h"

namespace record {

// Sets the radio up from `radio` through `lease`, `stop` cancelling a step
// under way; returns how the start shows it ("1r1t, RX1 and TX1"). Throws
// ServerError for a step the server refuses, Stopped for a stop.
std::string set_up_radio(Lease &lease, const RadioSettings &radio, const std::atomic<bool> &stop);

}  // namespace record

#endif /* __ZESDR_PLAY_SERVER_RADIO_RADIO_H__ */
