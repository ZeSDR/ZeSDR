/*
 * lease.cc: the radio's lease, taken, held and given back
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

#include "server/session/lease.h"

#include <string>

namespace record {

namespace pb = zesdr::v1;

// A place in the line, told under "Waiting" (the library's CONTROL_PLACE).
const char kWaitingLabel[] = "Waiting";
// Milliseconds a release may take: the radio is powered down before its
// reply (the library's CONTROL_RELEASE_WAIT).
const int kReleaseWaitMs = 30000;

Lease::Lease(Session &session, Status &display, const std::atomic<bool> &stop)
    : session_(session), epoch_(0), held_(false)
{
    // The request, its places told as they come; a stop leaves the line.
    session_.forget_lease_end();
    pb::ClientMessage acquire;
    acquire.mutable_acquire_control();
    const pb::Response reply = session_.call(acquire, &stop, [&display](const pb::Event &event) {
        if (event.has_control() && event.control().has_queued())
            display.line(kWaitingLabel,
                         "for the radio's lease, place " + std::to_string(event.control().queued()) + " in the line");
    });
    epoch_ = reply.acquire_control().epoch();
    held_ = true;

    // A grant that crossed a stop, given back.
    if (stop) {
        release();
        throw Stopped();
    }
}

Lease::~Lease()
{
    try {
        release();
    } catch (const std::exception &) {
        // The release's failure is release()'s caller's to report; here the
        // lease goes with its connection, which the server notices.
    }
}

pb::Response Lease::request(pb::ClientMessage message, const std::atomic<bool> *stop)
{
    message.set_epoch(epoch_);
    return session_.call(message, stop);
}

void Lease::release()
{
    // Once, and not for a lease the server ended.
    if (!held_)
        return;
    held_ = false;
    if (session_.lease_ended())
        return;

    // The release, its reply awaited; NOT_CONTROLLER: it had ended.
    pb::ClientMessage release;
    release.mutable_release_control();
    release.set_epoch(epoch_);
    try {
        session_.call(release, nullptr, Session::EventHandler(), kReleaseWaitMs);
    } catch (const ServerError &e) {
        if (e.code() != pb::Error::NOT_CONTROLLER)
            throw;
    }
}

}  // namespace record
