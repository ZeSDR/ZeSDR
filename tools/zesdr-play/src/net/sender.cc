/*
 * sender.cc: the play's packets packed and sent, on a thread of its own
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

#include "net/sender.h"

#include <sys/socket.h>
#include <sys/uio.h>

#include <cerrno>
#include <chrono>
#include <cstring>
#include <stdexcept>

#include "iq_format.h"
#include "packet_types.h"
#include "util/common.h"
#include "util/config.h"

namespace record {

Sender::Sender(int socket, const PlayFile &file, Pacing &pacing, unsigned mask, size_t sets, uint64_t repeat)
    : socket_(socket), file_(file), pacing_(pacing), mask_(mask), sets_(sets),
      packet_bytes_(IQ_HEADER_SIZE + sets * file.channels() * IQ_SAMPLE_SIZE), repeat_(repeat), round_(0), set_(0),
      buffer_(kSendBatch * packet_bytes_), finished_(false), failed_(false), first_(0), end_(0), packets_(0), sets_sent_(0),
      zeros_(0), payload_(0), wire_(0), seconds_(0)
{
}

Sender::~Sender()
{
    join();
}

void Sender::start(const std::atomic<bool> &stop)
{
    thread_ = std::thread(&Sender::run, this, std::cref(stop));
}

void Sender::join()
{
    if (thread_.joinable())
        thread_.join();
}

// `count` packets packed into the buffer, the first for `counter`, each
// the next sets of the file; fewer where the last round ends, its last
// packet filled with zeros, and `last` set. Returns the packets packed.
unsigned Sender::pack(unsigned count, uint64_t counter, bool *last)
{
    const unsigned parts = 2 * file_.channels();
    for (unsigned k = 0; k < count; ++k) {
        // The header: the host's space is no limit, the packet's counter
        // its first set's.
        uint8_t *packet = &buffer_[k * packet_bytes_];
        iq_set_type(packet, PACKET_TYPE_IQ_SAMPLES);
        iq_set_free_kb(packet, IQ_FREE_KB_MORE);
        iq_set_sets(packet, static_cast<uint16_t>(sets_));
        iq_set_channels(packet, static_cast<uint16_t>(mask_));
        iq_set_counter(packet, counter + k * sets_);

        // Its sets, the file's from where the last packet ended, round
        // after round; zeros behind the last round's last set.
        uint8_t *sample = packet + IQ_HEADER_SIZE;
        for (size_t s = 0; s < sets_; ++s) {
            const bool played = !repeat_ || round_ < repeat_;
            for (unsigned part = 0; part < parts; part += 2, sample += IQ_SAMPLE_SIZE)
                iq_sample_pack(sample, played ? file_.twelve_bit(set_, part) : 0,
                               played ? file_.twelve_bit(set_, part + 1) : 0);
            if (!played) {
                ++zeros_;
                continue;
            }
            ++sets_sent_;
            if (++set_ == file_.sets()) {
                set_ = 0;
                ++round_;
            }
        }

        // The last packet ends the play.
        if (repeat_ && round_ == repeat_) {
            *last = true;
            return k + 1;
        }
    }
    return count;
}

// `count` packets of the buffer sent, as many a call as the kernel takes.
void Sender::send(unsigned count)
{
    // A message a packet, on the connected socket.
    struct iovec parts[kSendBatch];
    struct mmsghdr messages[kSendBatch];
    memset(messages, 0, sizeof messages);
    for (unsigned k = 0; k < count; ++k) {
        parts[k].iov_base = &buffer_[k * packet_bytes_];
        parts[k].iov_len = packet_bytes_;
        messages[k].msg_hdr.msg_iov = &parts[k];
        messages[k].msg_hdr.msg_iovlen = 1;
    }

    // Sent until all have gone; a signal's interruption tried again.
    for (unsigned sent = 0; sent < count;) {
        const int n = sendmmsg(socket_, messages + sent, count - sent, 0);
        if (n < 0 && errno == EINTR)
            continue;
        if (n < 0)
            system_error("send to the board");
        sent += static_cast<unsigned>(n);
    }
}

void Sender::run(const std::atomic<bool> &stop)
{
    try {
        // The first set's counter, lead ahead of the board's.
        uint64_t counter;
        if (!pacing_.first(stop, &counter))
            return;
        first_ = counter;
        end_ = counter;

        // Batch after batch, as the pace lets them go, until the last
        // round is sent or the stop; the time from the first send on.
        std::chrono::steady_clock::time_point began;
        for (bool last = false; !last;) {
            const unsigned allowed = pacing_.take(packet_bytes_, counter, static_cast<uint32_t>(sets_), kSendBatch, stop);
            if (!allowed)
                return;
            const unsigned count = pack(allowed, counter, &last);
            if (!packets_)
                began = std::chrono::steady_clock::now();
            send(count);
            seconds_ = std::chrono::duration<double>(std::chrono::steady_clock::now() - began).count();
            counter += count * sets_;
            end_ = counter;
            packets_ += count;
            payload_ += count * packet_bytes_;
            wire_ += count * wire_bytes(packet_bytes_);
        }
        finished_ = true;
    } catch (const std::exception &e) {
        error_ = e.what();
        failed_ = true;
    }
}

}  // namespace record
