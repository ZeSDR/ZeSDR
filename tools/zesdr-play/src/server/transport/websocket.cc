/*
 * websocket.cc: the TLS 1.3 WebSocket to the radio server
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
 * The handshakes run on the connection's thread, each awaited by the
 * caller through a future (its error thrown as
 * boost::system::system_error), each bounded: TCP and TLS by the TCP stream's
 * expiry, the WebSocket's by its own timeout, the name's lookup by its
 * future's wait. From then on every operation on the stream is begun on
 * the connection's thread alone: one read, one write and one ping at a
 * time, as Beast allows them together.
 */

#include "server/transport/websocket.h"

#include <openssl/evp.h>
#include <openssl/ssl.h>
#include <openssl/x509.h>

#include <stdexcept>

#include <boost/asio/ip/tcp.hpp>
#include <boost/asio/post.hpp>
#include <boost/asio/use_future.hpp>
#include <boost/beast/http.hpp>
#include <boost/beast/ssl.hpp>

#include "server/auth/pins.h"
#include "zesdr.pb.h"
#include "zesdr_constants.h"

namespace record {

namespace asio = boost::asio;
namespace beast = boost::beast;
namespace http = beast::http;
namespace websocket = beast::websocket;
typedef asio::ip::tcp tcp;
typedef std::chrono::steady_clock Clock;

const int kOpenSeconds = 10;                // the TCP, TLS and WebSocket handshakes, each
const int kCloseSeconds = 3;                // the WebSocket's closing handshake
const char kApiPath[] = "/api";             // the WebSocket's path on the board
const char kUserAgent[] = "zesdr-play";
const char kTlsGroups[] = "X25519";         // the key exchange (ARCH-110)
const unsigned char kAlpn[] = "\x08http/1.1";   // HTTP/1.1 alone (ARCH-096)
const std::chrono::milliseconds kHeartbeat(ZESDR_HEARTBEAT_INTERVAL_MS);
const std::chrono::milliseconds kLost(ZESDR_HOLDER_LOST_MS);

std::string Connection::subprotocol()
{
    return zesdr::v1::ClientMessage::descriptor()->file()->package();
}

// The TLS context: TLS 1.3 alone, X25519, HTTP/1.1, no chain or name
// checked, the pin standing in for them (ARCH-110).
static asio::ssl::context tls_context()
{
    asio::ssl::context tls(asio::ssl::context::tls_client);
    SSL_CTX *native = tls.native_handle();
    if (SSL_CTX_set_min_proto_version(native, TLS1_3_VERSION) != 1 ||
        SSL_CTX_set_max_proto_version(native, TLS1_3_VERSION) != 1 ||
        SSL_CTX_set1_groups_list(native, kTlsGroups) != 1 ||
        SSL_CTX_set_alpn_protos(native, kAlpn, sizeof kAlpn - 1) != 0)
        throw std::runtime_error("OpenSSL refused TLS 1.3 with X25519");
    tls.set_verify_mode(asio::ssl::verify_none);
    return tls;
}

Connection::Connection(const BoardAddress &address, const std::string &pins, const std::string &fingerprint)
    : work_(asio::make_work_guard(io_)), tls_(tls_context()), ws_(io_, tls_), heartbeat_(io_), writing_(false),
      pinging_(false), ended_(false), started_(false), closing_(false), closing_started_(false),
      closed_(false)
{
    // The connection's thread, for the handshakes and all that follows.
    thread_ = std::thread([this] { io_.run(); });

    // The handshakes; a failure of the network named with the address and
    // how to give another, a refused certificate as it is.
    try {
        open(address, pins, fingerprint);
    } catch (const boost::system::system_error &e) {
        close();
        throw std::runtime_error("cannot reach the radio server at " + address.text() + " (" + address.source +
                                 "): " + e.code().message() + "; another address is given as [server] device or in " +
                                 ZESDR_ADDRESS_VARIABLE);
    } catch (...) {
        close();
        throw;
    }
}

Connection::~Connection()
{
    close();
}

void Connection::open(const BoardAddress &address, const std::string &pins, const std::string &fingerprint)
{
    // The address's lookup, bounded by its wait.
    tcp::resolver resolver(io_);
    std::future<tcp::resolver::results_type> found =
        resolver.async_resolve(address.host, std::to_string(address.port), asio::use_future);
    if (found.wait_for(std::chrono::seconds(kOpenSeconds)) != std::future_status::ready)
        resolver.cancel();
    const tcp::resolver::results_type endpoints = found.get();

    // TCP, then TLS with the board's name where it is one, each within the
    // TCP stream's expiry.
    beast::tcp_stream &tcp_stream = beast::get_lowest_layer(ws_);
    tcp_stream.expires_after(std::chrono::seconds(kOpenSeconds));
    tcp_stream.async_connect(endpoints, asio::use_future).get();
    peer_ = tcp_stream.socket().remote_endpoint().address().to_string();
    boost::system::error_code not_ip;
    asio::ip::make_address(address.host, not_ip);
    if (not_ip && SSL_set_tlsext_host_name(ws_.next_layer().native_handle(), address.host.c_str()) != 1)
        throw std::runtime_error("OpenSSL refused the board's name " + address.host);
    tcp_stream.expires_after(std::chrono::seconds(kOpenSeconds));
    ws_.next_layer().async_handshake(asio::ssl::stream_base::client, asio::use_future).get();

    // The certificate pinned, before anything of the protocol is sent.
    certificate_ = peer_certificate();
    std::string hex;
    for (unsigned char c : certificate_) {
        static const char digits[] = "0123456789abcdef";
        hex += digits[c >> 4];
        hex += digits[c & 0xf];
    }
    check_pin(pins, pin_name(address.host, address.port), hex, fingerprint);

    // The WebSocket, its subprotocol asked for and agreed, its messages
    // bounded (ARCH-114).
    tcp_stream.expires_never();
    ws_.set_option(websocket::stream_base::timeout{std::chrono::seconds(kOpenSeconds), websocket::stream_base::none(),
                                                   false});
    ws_.set_option(websocket::stream_base::decorator([](websocket::request_type &request) {
        request.set(http::field::sec_websocket_protocol, subprotocol());
        request.set(http::field::user_agent, kUserAgent);
    }));
    ws_.read_message_max(ZESDR_MESSAGE_SIZE);
    websocket::response_type response;
    ws_.async_handshake(response, address.text(), kApiPath, asio::use_future).get();
    if (response[http::field::sec_websocket_protocol] != subprotocol())
        throw std::runtime_error("the server at " + address.text() + " agreed to no " + subprotocol());
}

std::string Connection::peer_certificate()
{
    // The certificate's DER, then its SHA-256.
    X509 *certificate = SSL_get1_peer_certificate(ws_.next_layer().native_handle());
    if (!certificate)
        throw std::runtime_error("the server showed no certificate");
    unsigned char *der = nullptr;
    const int length = i2d_X509(certificate, &der);
    X509_free(certificate);
    unsigned char digest[EVP_MAX_MD_SIZE];
    unsigned int size = 0;
    const bool hashed = length > 0 && EVP_Digest(der, static_cast<size_t>(length), digest, &size, EVP_sha256(), nullptr) == 1;
    OPENSSL_free(der);
    if (!hashed)
        throw std::runtime_error("the server's certificate could not be hashed");
    return std::string(reinterpret_cast<const char *>(digest), size);
}

void Connection::start(MessageHandler on_message, EndHandler on_end)
{
    on_message_ = std::move(on_message);
    on_end_ = std::move(on_end);
    started_ = true;
    asio::post(io_, [this] {
        // Every frame from the server counts as its word, a ping or a pong
        // among them; the first read and the first heartbeat.
        heard_ = Clock::now();
        ws_.control_callback([this](websocket::frame_type, beast::string_view) { heard_ = Clock::now(); });
        read();
        beat();
    });
}

void Connection::read()
{
    ws_.async_read(buffer_, [this](beast::error_code error, size_t) {
        // The connection's end: the server's close, or a failure.
        if (error) {
            end(error == websocket::error::closed ? "the server closed the connection"
                                                  : "the connection ended: " + error.message());
            read_ended_.set_value();
            return;
        }

        // A message, binary as the subprotocol's are, to the handler; a
        // text message, or one the handler refuses, ends the connection,
        // and the read after it ends.
        heard_ = Clock::now();
        const std::string message = beast::buffers_to_string(buffer_.data());
        buffer_.consume(buffer_.size());
        const std::string refused = ws_.got_binary() ? on_message_(message)
                                                     : "a text message on the binary subprotocol " + subprotocol();
        if (!refused.empty())
            end(refused);
        read();
    });
}

void Connection::send(std::string message)
{
    asio::post(io_, [this, message = std::move(message)]() mutable {
        if (ended_ || closing_)
            return;
        outgoing_.push_back(std::move(message));
        if (!writing_)
            write();
    });
}

void Connection::write()
{
    writing_ = true;
    ws_.binary(true);
    ws_.async_write(asio::buffer(outgoing_.front()), [this](beast::error_code error, size_t) {
        // The next message, or the end; a close that waited for the write
        // begins.
        outgoing_.pop_front();
        writing_ = false;
        if (error)
            end("a message could not be sent: " + error.message());
        else if (!outgoing_.empty())
            write();
        else if (closing_)
            close_now();
    });
}

void Connection::beat()
{
    heartbeat_.expires_after(kHeartbeat);
    heartbeat_.async_wait([this](beast::error_code error) {
        if (error || ended_ || closing_)
            return;
        // Silence for kLost ends the connection; else a ping, one at a time
        // (ARCH-107).
        if (Clock::now() - heard_ > kLost) {
            end("no word from the server for " + std::to_string(kLost.count() / 1000) + " s");
            return;
        }
        if (!pinging_) {
            pinging_ = true;
            ws_.async_ping({}, [this](beast::error_code ping_error) {
                pinging_ = false;
                if (ping_error)
                    end("a ping could not be sent: " + ping_error.message());
                else if (closing_)
                    close_now();
            });
        }
        beat();
    });
}

void Connection::end(const std::string &why)
{
    // Once: the handler told, the socket closed, which ends every operation
    // under way.
    if (ended_)
        return;
    ended_ = true;
    heartbeat_.cancel();
    if (on_end_)
        on_end_(why);
    beast::error_code ignored;
    beast::get_lowest_layer(ws_).socket().close(ignored);
}

void Connection::close_now()
{
    // The closing handshake, once neither a write nor a ping is under way;
    // the read under way takes the server's close and ends.
    if (ended_ || writing_ || pinging_ || closing_started_)
        return;
    closing_started_ = true;
    ws_.async_close(websocket::close_code::normal, [this](beast::error_code error) {
        if (error)
            end("the connection's close failed: " + error.message());
    });
}

void Connection::close()
{
    if (closed_.exchange(true))
        return;

    // A started connection's closing handshake, awaited for kCloseSeconds;
    // one that never started has no read to wait for.
    std::future<void> read_ended = read_ended_.get_future();
    if (started_) {
        asio::post(io_, [this] {
            closing_ = true;
            heartbeat_.cancel();
            close_now();
        });
        read_ended.wait_for(std::chrono::seconds(kCloseSeconds));
    }

    // The connection's thread ended, then the socket closed, which no
    // thread touches any more.
    work_.reset();
    io_.stop();
    if (thread_.joinable())
        thread_.join();
    beast::error_code ignored;
    beast::get_lowest_layer(ws_).socket().close(ignored);
}

}  // namespace record
