/*
 * websocket.h: the TLS 1.3 WebSocket to the radio server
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
 * One connection to the server's /api, as the Python library opens it
 * (host/zesdr_client/transport.py): TCP, then TLS 1.3 alone with X25519
 * for the key exchange through OpenSSL, HTTP/1.1, no chain or name checked,
 * the certificate compared with the board's pin (pins.h) before the
 * WebSocket's upgrade request is sent (ARCH-110); then the WebSocket
 * through Boost.Beast with the subprotocol zesdr.v1, binary, one message a
 * protocol message, a message the server sends at most ZESDR_MESSAGE_SIZE
 * (ARCH-114).
 *
 * Once started, the connection runs on a thread of its own, the one that
 * touches the stream: it reads every message and hands it to the caller's
 * handler, answers the server's pings (Beast does, while it reads), and
 * pings the server every heartbeat; when nothing came from the server for
 * ZESDR_HOLDER_LOST_MS, or the connection fails, it ends, and the
 * handler of its end is told why (ARCH-107). Messages are sent from any
 * thread, in the order they are given.
 */

#ifndef __ZESDR_PLAY_SERVER_TRANSPORT_WEBSOCKET_H__
#define __ZESDR_PLAY_SERVER_TRANSPORT_WEBSOCKET_H__

#include <atomic>
#include <chrono>
#include <deque>
#include <functional>
#include <future>
#include <memory>
#include <string>
#include <thread>

#include <boost/asio/executor_work_guard.hpp>
#include <boost/asio/io_context.hpp>
#include <boost/asio/ssl.hpp>
#include <boost/asio/steady_timer.hpp>
#include <boost/beast/core.hpp>
#include <boost/beast/websocket.hpp>

#include "server/transport/address.h"

namespace record {

class Connection {
  public:
    // A message's handler returns "" to go on, or why the message ends the
    // connection.
    typedef std::function<std::string(const std::string &message)> MessageHandler;
    typedef std::function<void(const std::string &why)> EndHandler;

    // Connects to `address` within kOpenSeconds, checks the certificate
    // against the file of pins `pins`, a first pin taken for `fingerprint`
    // alone, and opens the WebSocket. Throws std::runtime_error, naming the
    // address and its source, for a connection that fails or a certificate
    // refused.
    Connection(const BoardAddress &address, const std::string &pins, const std::string &fingerprint);

    // Ends the connection (close()).
    ~Connection();

    Connection(const Connection &) = delete;
    Connection &operator=(const Connection &) = delete;

    // Starts reading and the heartbeat: each message to `on_message`, the
    // connection's end, once, to `on_end`, both on the connection's thread.
    void start(MessageHandler on_message, EndHandler on_end);

    // Sends `message` as one binary message, after those sent before.
    void send(std::string message);

    // Closes the WebSocket, waits for its end up to kCloseSeconds, and ends
    // the connection's thread; once, from any thread but the connection's.
    void close();

    const std::string &certificate() const { return certificate_; }   // the pinned SHA-256, 32 bytes
    const std::string &peer() const { return peer_; }                 // the board's IP address

    // The protocol's subprotocol: its package's name, zesdr.v1.
    static std::string subprotocol();

  private:
    typedef boost::beast::websocket::stream<boost::asio::ssl::stream<boost::beast::tcp_stream> > Stream;

    void open(const BoardAddress &address, const std::string &pins, const std::string &fingerprint);
    std::string peer_certificate();
    void read();
    void write();
    void beat();
    void end(const std::string &why);
    void close_now();

    boost::asio::io_context io_;
    boost::asio::executor_work_guard<boost::asio::io_context::executor_type> work_;
    boost::asio::ssl::context tls_;
    Stream ws_;
    std::thread thread_;
    boost::asio::steady_timer heartbeat_;
    boost::beast::flat_buffer buffer_;
    std::deque<std::string> outgoing_;
    bool writing_, pinging_, ended_, started_;
    bool closing_, closing_started_;               // close() asked; the closing handshake begun
    std::chrono::steady_clock::time_point heard_;   // the last frame from the server
    MessageHandler on_message_;
    EndHandler on_end_;
    std::promise<void> read_ended_;
    std::atomic<bool> closed_;
    std::string certificate_, peer_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_SERVER_TRANSPORT_WEBSOCKET_H__ */
