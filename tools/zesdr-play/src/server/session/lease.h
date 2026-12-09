/*
 * lease.h: the radio's lease, taken, held and given back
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
 * The lease from the client's side, as the Python library's Control has
 * it (host/zesdr_client/control.py; ARCH-107, ARCH-108): asked for at the
 * take's start, waiting in the line, each place told as it changes; a
 * stop while waiting leaves the line, and a grant that crossed the cancel
 * is given back. While it is held every request of the holder carries its
 * epoch. Given back once, at the end, its reply awaited: the server then
 * has powered the radio down. A lease that the server ended already (an
 * event, or NOT_CONTROLLER) is not given back again. The heartbeat that
 * keeps it is the connection's (websocket.h).
 */

#ifndef __ZESDR_PLAY_SERVER_SESSION_LEASE_H__
#define __ZESDR_PLAY_SERVER_SESSION_LEASE_H__

#include <atomic>
#include <cstdint>

#include "display/status.h"
#include "server/session/session.h"
#include "zesdr.pb.h"

namespace record {

class Lease {
  public:
    // Asks `session` for the lease and waits for it, each place in the line
    // told on `display`. Throws Stopped when `stop` is set first, the line
    // left; ServerError for a lease refused.
    Lease(Session &session, Status &display, const std::atomic<bool> &stop);

    // Gives the lease back where release() has not.
    ~Lease();

    Lease(const Lease &) = delete;
    Lease &operator=(const Lease &) = delete;

    // The holder's request `message`, with the lease's epoch: its reply, as
    // Session::call gives it, `stop` cancelling it.
    zesdr::v1::Response request(zesdr::v1::ClientMessage message, const std::atomic<bool> *stop = nullptr);

    // Gives the lease back and waits for the reply; once. Throws
    // ServerError or std::runtime_error for a release that fails.
    void release();

    uint64_t epoch() const { return epoch_; }

  private:
    Session &session_;
    uint64_t epoch_;
    bool held_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_SERVER_SESSION_LEASE_H__ */
