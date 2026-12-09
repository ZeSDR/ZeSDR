/*
 * server_take.cc: the take set up through the radio server, and taken down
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

#include "app/server_take.h"

#include <stdexcept>
#include <string>

#include "net/packet.h"
#include "server/radio/radio.h"
#include "server/transport/address.h"

namespace record {

ServerTake::ServerTake(const Settings &settings, const Login &login, Recorder &recorder,
                       const std::atomic<bool> &stop)
    : display_(recorder.display())
{
    try {
        // The board, logged in.
        const BoardAddress address = board_address(settings.server.device, settings.server.device_from);
        session_.reset(new Session(address, settings.server.fingerprint, login));
        display_.line("Board", session_->board() + " at " + address.text() + ", logged in with " + login.shown());

        // The lease, waited for in the line.
        lease_.reset(new Lease(*session_, display_, stop));
        display_.line("Lease", "held");

        // The radio set up, then the source started, its slot pointed at
        // the recorder's socket.
        if (settings.radio.given)
            display_.line("Radio", set_up_radio(*lease_, settings.radio, stop) + ", set up");
        source_.reset(new Source(*lease_));
        const std::string slot = source_->start(
            settings, recorder.port(), session_->peer(),
            [&recorder](const std::string &board, uint16_t port) { recorder.take_from(board, port); }, stop);
        display_.line("Slot", slot);
        if (const ScanDescription *scan = source_->scan())
            recorder.describe_scan(*scan);
        if (const DownmixDescription *downmix = source_->downmix())
            recorder.describe_downmix(*downmix);

        // The play readied: its packets as large as the SDR's MTU lets
        // slot 1 carry, the stream's counts read at its end.
        if (Player *player = recorder.player()) {
            const size_t sets = iq_sets_in(source_->sdr_mtu(), settings.play.channels);
            if (!sets)
                throw std::runtime_error("an SDR MTU of " + std::to_string(source_->sdr_mtu()) +
                                         " bytes carries no packet of samples");
            player->ready(sets, [this]() { return source_->end_play(); });
        }
    } catch (...) {
        try {
            end();
        } catch (const std::exception &e) {
            display_.line("Warning", "taking the radio down failed: " + std::string(e.what()), true);
        }
        throw;
    }
}

ServerTake::~ServerTake()
{
    try {
        end();
    } catch (const std::exception &) {
        // end()'s failure is its caller's to report; the server ends the
        // lease with the connection.
    }
}

void ServerTake::end()
{
    // The source off, then the lease given back, each tried; once.
    std::string failed;
    if (source_) {
        try {
            source_->stop();
        } catch (const std::exception &e) {
            failed = e.what();
        }
        source_.reset();
    }
    if (lease_) {
        try {
            lease_->release();
            display_.line("Lease", "given back");
        } catch (const std::exception &e) {
            if (failed.empty())
                failed = std::string("the lease's release failed: ") + e.what();
        }
        lease_.reset();
    }
    session_.reset();
    if (!failed.empty())
        throw std::runtime_error(failed);
}

}  // namespace record
