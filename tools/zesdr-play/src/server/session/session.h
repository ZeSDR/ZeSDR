/*
 * session.h: a logged-in connection to the radio server and its requests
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
 * The session, as the Python library's Board holds it
 * (host/zesdr_client/board.py): the connection opened (websocket.h),
 * hello, the login where the connection needs one (login.h), hello again
 * for the board's name; then requests, each with an id of its own, from
 * any thread, each answered once. The connection's thread hands every
 * message over as it arrives: a reply to the request that waits for it,
 * an event of a request to that request's handler, an event of none
 * noted where it ends the lease (ControlEvent.ended) and else dropped. A
 * message that does not decode ends the connection, and every request
 * still waiting fails with the connection's end. A request waits until it
 * is answered, the connection ends, its time runs out, or a stop is asked
 * (Ctrl-C, SIGTERM): then it is cancelled on the server and its answer
 * awaited, as the library cancels a request on Ctrl-C.
 */

#ifndef __ZESDR_PLAY_SERVER_SESSION_SESSION_H__
#define __ZESDR_PLAY_SERVER_SESSION_SESSION_H__

#include <atomic>
#include <condition_variable>
#include <cstdint>
#include <functional>
#include <map>
#include <memory>
#include <mutex>
#include <stdexcept>
#include <string>

#include "server/auth/login.h"
#include "server/transport/address.h"
#include "server/transport/websocket.h"
#include "zesdr.pb.h"

namespace record {

// A request answered with an error: "REQUEST: CODE: reason".
class ServerError : public std::runtime_error {
  public:
    ServerError(const std::string &request, const zesdr::v1::Error &error);

    zesdr::v1::Error::Code code() const { return code_; }

  private:
    zesdr::v1::Error::Code code_;
};

// A wait that a stop cut short: the request cancelled on the server.
class Stopped : public std::runtime_error {
  public:
    Stopped() : std::runtime_error("stopped") {}
};

class Session {
  public:
    typedef std::function<void(const zesdr::v1::Event &)> EventHandler;

    // Connects to `address`, its certificate checked against the file of
    // pins (pins.h) with [server] fingerprint (`fingerprint`), says hello
    // and logs in by `login`. Throws std::runtime_error for a connection
    // that fails, a certificate refused, a server of another version, and
    // ServerError for a login refused.
    Session(const BoardAddress &address, const std::string &fingerprint, const Login &login);

    // Closes the connection (close()).
    ~Session();

    // Sends `message` with an id of its own (its `id` set here) and returns
    // the reply: of the request's kind, or ServerError for an error. Each of
    // the request's events goes to `on_event`, on the connection's thread.
    // With `stop` set while it waits, the request is cancelled and its
    // answer awaited: Stopped once it is cancelled, its reply where that
    // crossed the cancel. `timeout_ms` (0: none) bounds the wait. Throws
    // std::runtime_error when the connection ends or the time runs out.
    zesdr::v1::Response call(zesdr::v1::ClientMessage message, const std::atomic<bool> *stop = nullptr,
                             EventHandler on_event = EventHandler(), int timeout_ms = 0);

    // Whether the server ended the lease this connection held
    // (ControlEvent.ended), since forget_lease_end().
    bool lease_ended() const { return lease_ended_; }
    void forget_lease_end() { lease_ended_ = false; }

    const std::string &board() const { return board_; }          // the board's name, from hello
    const std::string &peer() const { return connection_.peer(); }   // its IP address

    // Closes the connection; a request still waiting fails.
    void close();

  private:
    // A request under way: its reply once it is in, or the connection's
    // end, and its events' handler.
    struct Pending {
        bool done;
        zesdr::v1::Response response;
        EventHandler on_event;

        Pending() : done(false) {}
    };

    void log_in(const Login &login);
    uint64_t submit(zesdr::v1::ClientMessage *message, EventHandler on_event);
    bool wait(uint64_t id, const std::atomic<bool> *stop, int timeout_ms, zesdr::v1::Response *response);
    std::string take(const std::string &bytes);
    void ended(const std::string &why);

    Connection connection_;
    std::mutex mutex_;              // pending_, ended_, next_id_
    std::condition_variable answered_;
    std::map<uint64_t, std::shared_ptr<Pending> > pending_;
    std::string ended_;             // why the connection ended; "": open
    uint64_t next_id_;
    std::atomic<bool> logged_in_, lease_ended_;
    std::string board_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_SERVER_SESSION_SESSION_H__ */
