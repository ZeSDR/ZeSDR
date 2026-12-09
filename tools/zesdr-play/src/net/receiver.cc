/*
 * receiver.cc: the UDP socket, received through io_uring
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

#include "net/receiver.h"

#include <arpa/inet.h>
#include <linux/sock_diag.h>
#include <netinet/in.h>
#include <sys/socket.h>
#include <unistd.h>

#include <algorithm>
#include <cerrno>
#include <chrono>
#include <cstring>
#include <stdexcept>

#include "util/common.h"

namespace record {

Receiver::Receiver(const std::string &address, int port, size_t socket_bytes, size_t ring_bytes)
    : port_(0), ring_refills_(0), out_of_buffers_(false)
{
    open_socket(address, port, socket_bytes);
    const size_t buffers = std::min(std::max(ring_bytes / kSlotBytes, 2 * kBlockSlots), kMaxBuffers);
    if (const char *failed = udp_ring_open(&ring_, socket_, buffers, kSlotBytes, kCompletionEntries)) {
        const int error = errno;
        close(socket_);
        errno = error;
        system_error(failed);
    }
}

Receiver::~Receiver()
{
    udp_ring_close(&ring_);
    close(socket_);
}

void Receiver::open_socket(const std::string &address, int port, size_t socket_bytes)
{
    socket_ = socket(AF_INET, SOCK_DGRAM, 0);
    if (socket_ < 0)
        system_error("socket");
    // The buffer asked for, then read back: the kernel reports twice what
    // it set, its own bookkeeping included (socket(7), SO_RCVBUF), kept as
    // what was set.
    int size = static_cast<int>(socket_bytes);
    socklen_t length = sizeof size;
    if (setsockopt(socket_, SOL_SOCKET, SO_RCVBUF, &size, sizeof size) < 0 ||
        getsockopt(socket_, SOL_SOCKET, SO_RCVBUF, &size, &length) < 0) {
        const int error = errno;
        close(socket_);
        errno = error;
        system_error("the socket's receive buffer");
    }
    socket_bytes_ = static_cast<size_t>(size) / 2;
    sockaddr_in local;
    memset(&local, 0, sizeof local);
    local.sin_family = AF_INET;
    local.sin_port = htons(static_cast<uint16_t>(port));
    const bool sound = inet_pton(AF_INET, address.c_str(), &local.sin_addr) == 1;
    socklen_t bound = sizeof local;
    if (!sound || bind(socket_, reinterpret_cast<sockaddr *>(&local), sizeof local) < 0 ||
        getsockname(socket_, reinterpret_cast<sockaddr *>(&local), &bound) < 0) {
        const int error = errno;
        close(socket_);
        if (!sound)
            throw std::runtime_error("not an IPv4 address: " + address);
        errno = error;
        system_error("bind");
    }
    port_ = ntohs(local.sin_port);
}

void Receiver::take_from(const std::string &address, uint16_t port)
{
    sockaddr_in remote;
    memset(&remote, 0, sizeof remote);
    remote.sin_family = AF_INET;
    remote.sin_port = htons(port);
    if (inet_pton(AF_INET, address.c_str(), &remote.sin_addr) != 1)
        throw std::runtime_error("not an IPv4 address: " + address);
    if (connect(socket_, reinterpret_cast<sockaddr *>(&remote), sizeof remote) < 0)
        system_error("connect to " + address + " port " + std::to_string(port));
}

size_t Receiver::fill(Block *block, int timeout_ms)
{
    block->ring = &ring_;
    size_t added = 0;
    const auto end = std::chrono::steady_clock::now() + std::chrono::milliseconds(timeout_ms);
    while (block->count < kBlockSlots && std::chrono::steady_clock::now() < end) {
        const int came = udp_ring_wait(&ring_, timeout_ms);
        if (came < 0)
            system_error("io_uring_enter");
        if (!came)
            break;
        // Each datagram's buffer and length, seen by the watcher; a run of
        // ENOBUFS (no buffer free) counted once, its datagrams waiting in
        // the socket's buffer meanwhile (receiver.h).
        uint16_t id;
        uint32_t length;
        for (udp_ring_event e; block->count < kBlockSlots && (e = udp_ring_next(&ring_, &id, &length)) != UDP_RING_NONE;) {
            if (e == UDP_RING_FAILED)
                system_error("receive");
            if (e == UDP_RING_NO_BUFFER && !out_of_buffers_)
                ++ring_refills_;
            out_of_buffers_ = e == UDP_RING_NO_BUFFER;
            if (e != UDP_RING_DATAGRAM)
                continue;
            block->ids[block->count] = id;
            block->lengths[block->count] = length;
            ++block->count;
            ++added;
            if (watcher_)
                watcher_(udp_ring_buffer(&ring_, id), length);
        }
    }
    return added;
}

uint64_t Receiver::socket_dropped() const
{
    uint32_t meminfo[SK_MEMINFO_VARS] = {0};
    socklen_t length = sizeof meminfo;
    if (getsockopt(socket_, SOL_SOCKET, SO_MEMINFO, meminfo, &length) < 0)
        system_error("the socket's drops (SO_MEMINFO)");
    return meminfo[SK_MEMINFO_DROPS];
}

void Receiver::recycle(Block *block)
{
    udp_ring_return(&ring_, block->ids.data(), block->count);
    block->count = 0;
}

}  // namespace record
