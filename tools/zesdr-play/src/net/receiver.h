/*
 * receiver.h: the UDP socket, received through io_uring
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
 * Datagrams land in a receive area of `ring` MiB, kSlotBytes a buffer,
 * through the project's one io_uring receiver (udp_ring.h): nothing is
 * copied on the way and no system call is made per datagram. A Block lists
 * up to kBlockSlots of them; recycle() gives a Block's buffers back to the
 * kernel once its samples are taken. When the kernel finds no buffer free,
 * the datagrams wait in the socket's buffer (`buffer` MiB, capped by
 * net.core.rmem_max) until the receive is armed again. Both are counted:
 * the times the area ran out of buffers, and the datagrams the kernel
 * dropped at the socket, its buffer full. A watcher, where one is set,
 * sees each datagram the moment it is taken, before its Block is handed
 * on: a play hears the board's announcements so (app/player.h). The
 * socket, once connected to the board's slot, is also the one a play's
 * packets are sent on (net/sender.h), as the Python library's IQ sends and
 * receives on one.
 */

#ifndef __ZESDR_PLAY_NET_RECEIVER_H__
#define __ZESDR_PLAY_NET_RECEIVER_H__

#include <cstddef>
#include <cstdint>
#include <functional>
#include <string>
#include <utility>
#include <vector>

#include "util/config.h"
#include "net/udp_ring.h"

namespace record {

// Datagrams received: each one's buffer in the receive area and its length.
struct Block {
    const struct udp_ring *ring;    // the ring whose buffers `ids` name
    std::vector<uint16_t> ids;      // each datagram's buffer
    std::vector<uint32_t> lengths;  // each datagram's length, its UDP payload
    size_t count;

    Block() : ring(nullptr), ids(kBlockSlots), lengths(kBlockSlots), count(0) {}
    const uint8_t *slot(size_t i) const { return udp_ring_buffer(ring, ids[i]); }
};

class Receiver {
  public:
    // Bound to `address`:`port`, a socket buffer of `socket_bytes` asked
    // for, a receive area of `ring_bytes` given to the kernel.
    Receiver(const std::string &address, int port, size_t socket_bytes, size_t ring_bytes);
    ~Receiver();

    int descriptor() const { return socket_; }      // the socket's, for a play's sender
    size_t socket_bytes() const { return socket_bytes_; }       // as the kernel set it
    uint16_t port() const { return port_; }                     // as bound, the system's choice for 0
    size_t ring_bytes() const { return ring_.buffers * kSlotBytes; }
    size_t blocks() const { return ring_.buffers / kBlockSlots; }    // Blocks the area can fill at once

    // The times the receive area ran out of buffers, counted by fill():
    // a run of UDP_RING_NO_BUFFER without a datagram between is one, as
    // the receive, armed again at once, ends again until a buffer is back.
    // Read on fill()'s thread.
    uint64_t ring_refills() const { return ring_refills_; }

    // The datagrams the kernel dropped at the socket since it was opened,
    // its buffer full (SO_MEMINFO's SK_MEMINFO_DROPS); throws when the
    // socket cannot tell.
    uint64_t socket_dropped() const;

    // Adds to `block` the datagrams that came, until it is full or
    // `timeout_ms` have passed; the number added.
    size_t fill(Block *block, int timeout_ms);

    // The Block's buffers back to the kernel; the Block empty.
    void recycle(Block *block);

    // The socket connected to the IPv4 `address` and `port`: from then on
    // it takes their datagrams and no other's.
    void take_from(const std::string &address, uint16_t port);

    // `watcher` called with each datagram and its length as fill() takes
    // it, on fill()'s thread; set before the first fill().
    typedef std::function<void(const uint8_t *datagram, uint32_t length)> Watcher;
    void watch(Watcher watcher) { watcher_ = std::move(watcher); }

  private:
    void open_socket(const std::string &address, int port, size_t socket_bytes);

    int socket_;
    size_t socket_bytes_;
    uint16_t port_;
    uint64_t ring_refills_;
    bool out_of_buffers_;           // the last completion was UDP_RING_NO_BUFFER
    Watcher watcher_;
    udp_ring ring_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_NET_RECEIVER_H__ */
