/*
 * session.cc: a logged-in connection to the radio server and its requests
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

#include "server/session/session.h"

#include <chrono>

#include "server/auth/pins.h"
#include "zesdr_constants.h"

namespace record {

namespace pb = zesdr::v1;

const char kClientName[] = "zesdr-play";       // the name hello gives the board's log
const size_t kNonceSize = 32;                  // a login's nonce (ARCH-105)
const int kPollMs = 100;                       // how often a wait looks at the stop
// Milliseconds a cancel's reply, and the cancelled request's answer, may
// take (the library's CONTROL_RELEASE_WAIT).
const int kCancelWaitMs = 30000;

// The request's name: its field of ClientMessage.request ("init").
static std::string name_of(const pb::ClientMessage &message)
{
    const google::protobuf::FieldDescriptor *field =
        pb::ClientMessage::descriptor()->FindFieldByNumber(message.request_case());
    return field ? field->name() : "a request";
}

// The protocol's version: the number of its package's name ("zesdr.v1").
static uint32_t api_version()
{
    const std::string package = Connection::subprotocol();
    return static_cast<uint32_t>(std::stoul(package.substr(package.rfind(".v") + 2)));
}

ServerError::ServerError(const std::string &request, const pb::Error &error)
    : std::runtime_error(request + ": " +
                         (pb::Error::Code_IsValid(error.code()) ? pb::Error::Code_Name(error.code())
                                                                : std::to_string(error.code())) +
                         ": " + error.reason()),
      code_(error.code())
{
}

Session::Session(const BoardAddress &address, const std::string &fingerprint, const Login &login)
    : connection_(address, known_boards(), fingerprint), next_id_(1), logged_in_(false), lease_ended_(false)
{
    // Every message from now on taken by take(); the connection's end ends
    // every request waiting.
    connection_.start([this](const std::string &bytes) { return take(bytes); },
                      [this](const std::string &why) { ended(why); });
    log_in(login);
}

Session::~Session()
{
    close();
}

void Session::close()
{
    connection_.close();
    ended("the connection was closed");
}

void Session::log_in(const Login &login)
{
    // The first hello, of this version.
    pb::ClientMessage hello;
    hello.mutable_hello()->set_api_version(api_version());
    hello.mutable_hello()->set_client(kClientName);
    pb::HelloReply reply = call(hello).hello();
    if (reply.api_version() != api_version())
        throw std::runtime_error("the server speaks version " + std::to_string(reply.api_version()) + ", not " +
                                 std::to_string(api_version()));

    // The login: the challenge's nonce signed with the key, or the token.
    if (reply.credential() != pb::CREDENTIAL_NONE)
        throw std::runtime_error("the server took this connection as logged in before its login");
    if (reply.nonce().size() != kNonceSize)
        throw std::runtime_error("a nonce of " + std::to_string(reply.nonce().size()) + " bytes, not " +
                                 std::to_string(kNonceSize));
    pb::ClientMessage message;
    *message.mutable_login() = login.request(reply.nonce(), connection_.certificate(), Connection::subprotocol());
    call(message);
    logged_in_ = true;

    // The full hello: the board's name.
    board_ = call(hello).hello().board();
}

uint64_t Session::submit(pb::ClientMessage *message, EventHandler on_event)
{
    // A new id, awaited before the message is sent, so that no reply is
    // missed.
    std::shared_ptr<Pending> pending(new Pending);
    pending->on_event = std::move(on_event);
    uint64_t id;
    {
        std::lock_guard<std::mutex> lock(mutex_);
        if (!ended_.empty())
            throw std::runtime_error(ended_);
        id = next_id_++;
        pending_[id] = pending;
    }
    message->set_id(id);

    // The message, within the size the connection takes (ARCH-114).
    const size_t limit = logged_in_ ? ZESDR_MESSAGE_SIZE : ZESDR_LOGIN_MESSAGE_SIZE;
    std::string bytes;
    if (message->ByteSizeLong() > limit || !message->SerializeToString(&bytes)) {
        std::lock_guard<std::mutex> lock(mutex_);
        pending_.erase(id);
        throw std::runtime_error(name_of(*message) + ": a request of more than the " + std::to_string(limit) +
                                 " bytes the server takes");
    }
    connection_.send(std::move(bytes));
    return id;
}

bool Session::wait(uint64_t id, const std::atomic<bool> *stop, int timeout_ms, pb::Response *response)
{
    // Until the reply, the connection's end, the time's end or the stop,
    // the stop looked at every kPollMs.
    const auto deadline = std::chrono::steady_clock::now() + std::chrono::milliseconds(timeout_ms);
    std::unique_lock<std::mutex> lock(mutex_);
    for (;;) {
        const auto found = pending_.find(id);
        if (found == pending_.end())
            throw std::runtime_error(ended_.empty() ? "a request lost its place" : ended_);
        if (found->second->done) {
            *response = found->second->response;
            pending_.erase(found);
            return true;
        }
        if (stop && *stop)
            return false;
        if (timeout_ms && std::chrono::steady_clock::now() >= deadline)
            throw std::runtime_error("no reply within " + std::to_string(timeout_ms / 1000) + " s");
        answered_.wait_for(lock, std::chrono::milliseconds(kPollMs));
    }
}

pb::Response Session::call(pb::ClientMessage message, const std::atomic<bool> *stop, EventHandler on_event,
                           int timeout_ms)
{
    // The request, and its reply.
    const std::string name = name_of(message);
    const int case_number = message.request_case();
    const uint64_t id = submit(&message, std::move(on_event));
    pb::Response response;
    if (!wait(id, stop, timeout_ms, &response)) {
        // A stop: the request cancelled, and its answer, a cancel or the
        // reply that crossed it, awaited.
        pb::ClientMessage cancel;
        cancel.mutable_cancel()->set_request_id(id);
        wait(submit(&cancel, EventHandler()), nullptr, kCancelWaitMs, &response);
        wait(id, nullptr, kCancelWaitMs, &response);
        if (response.has_error() && response.error().code() == pb::Error::CANCELLED)
            throw Stopped();
    }

    // An error, or a reply of the request's kind (the reply's field has the
    // request's number).
    if (response.has_error())
        throw ServerError(name, response.error());
    if (static_cast<int>(response.reply_case()) != case_number)
        throw std::runtime_error(name + " answered with another reply");
    return response;
}

std::string Session::take(const std::string &bytes)
{
    // The message, decoded; one that does not decode ends the connection.
    pb::ServerMessage message;
    if (!message.ParseFromString(bytes))
        return "a message from the server that does not decode";

    // A reply ends its request; an event of a request goes to its handler.
    std::shared_ptr<Pending> pending;
    {
        std::lock_guard<std::mutex> lock(mutex_);
        const auto found = message.id() ? pending_.find(message.id()) : pending_.end();
        if (found != pending_.end())
            pending = found->second;
        if (pending && message.has_response()) {
            pending->response = message.response();
            pending->done = true;
            answered_.notify_all();
            return "";
        }
    }
    if (pending && message.has_event() && pending->on_event) {
        pending->on_event(message.event());
        return "";
    }

    // An event of none: the lease's end noted; anything else dropped.
    if (!message.id() && message.has_event() && message.event().has_control() &&
        message.event().control().has_ended())
        lease_ended_ = true;
    return "";
}

void Session::ended(const std::string &why)
{
    // Every request still waiting ends with the connection.
    std::lock_guard<std::mutex> lock(mutex_);
    if (ended_.empty())
        ended_ = why;
    for (auto it = pending_.begin(); it != pending_.end();)
        it = it->second->done ? std::next(it) : pending_.erase(it);
    answered_.notify_all();
}

}  // namespace record
