/*
 * server_take.h: the take set up through the radio server, and taken down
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
 * With [server], before the recorder receives: the connection opened and
 * logged in (session.h), the lease taken, waiting in the line (lease.h),
 * [radio] set up (radio.h) and the source started, its slot pointed at
 * the recorder's port (source.h), a scan's or the downmixers' set-up
 * handed to the recorder for the take's description (ARCH-123, ARCH-124),
 * and with [play] the player readied for the SDR's MTU, transmit on; each
 * on standard error as it is done.
 * At the end, Ctrl-C and SIGTERM included, what it switched on is switched
 * off and the lease given back, the radio then powered down by the server
 * (ARCH-108). A step that fails, or a stop before the take, takes down
 * what was set up before it is thrown.
 */

#ifndef __ZESDR_PLAY_APP_SERVER_TAKE_H__
#define __ZESDR_PLAY_APP_SERVER_TAKE_H__

#include <atomic>
#include <memory>

#include "app/recorder.h"
#include "server/auth/login.h"
#include "server/radio/source.h"
#include "server/session/lease.h"
#include "server/session/session.h"
#include "settings/settings.h"

namespace record {

class ServerTake {
  public:
    // Sets the take up for `recorder` from `settings`, logged in by
    // `login`; `stop` ends a wait. Throws Stopped for a stop, ServerError
    // for a request refused, std::runtime_error for anything else.
    ServerTake(const Settings &settings, const Login &login, Recorder &recorder, const std::atomic<bool> &stop);

    // Ends it (end()) where that was not done, failures dropped.
    ~ServerTake();

    ServerTake(const ServerTake &) = delete;
    ServerTake &operator=(const ServerTake &) = delete;

    // Switches the source off and gives the lease back, once; the first
    // failure thrown after both were tried.
    void end();

  private:
    Status &display_;
    std::unique_ptr<Session> session_;
    std::unique_ptr<Lease> lease_;
    std::unique_ptr<Source> source_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_APP_SERVER_TAKE_H__ */
