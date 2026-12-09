/*
 * sender.h: the play's packets packed and sent, on a thread of its own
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
 * The sender of a play: a thread that packs the file's sets into packets of
 * the IQ stream by the generated iq_format.h (type 1, the host's space
 * announced as IQ_FREE_KB_MORE, `sets` sets of `mask`'s channels, each
 * packet for the counter of its first set) and sends them on the socket the
 * receiver connected to slot 1 on the board, with sendmmsg, kSendBatch at
 * most a call. The first set goes `lead` ahead of the board's counter, the
 * others back to back, as play/pacing/pacing.h lets them go. The file is
 * played `repeat` times, its sets following on across its end (0: until the
 * sender is stopped); the last packet is filled with zeros to a whole one,
 * so that every packet has `sets` sets and a full duplex reply as many. A
 * send that fails ends the thread with the error.
 */

#ifndef __ZESDR_PLAY_NET_SENDER_H__
#define __ZESDR_PLAY_NET_SENDER_H__

#include <atomic>
#include <cstddef>
#include <cstdint>
#include <string>
#include <thread>
#include <vector>

#include "play/file/play_file.h"
#include "play/pacing/pacing.h"

namespace record {

class Sender {
  public:
    // Plays `file` on the connected `socket`, `repeat` times (0: until
    // stopped), in packets of `sets` sets of `mask`'s channels, paced by
    // `pacing`. Nothing is sent before start().
    Sender(int socket, const PlayFile &file, Pacing &pacing, unsigned mask, size_t sets, uint64_t repeat);

    // The thread stopped by `stop` and joined, where it runs.
    ~Sender();

    Sender(const Sender &) = delete;
    Sender &operator=(const Sender &) = delete;

    // The thread started; `stop` ends it.
    void start(const std::atomic<bool> &stop);

    // The thread waited for; once it has ended, error() is its own.
    void join();

    // Whether every packet was sent, whether a send failed, and the
    // counter behind the last packet sent.
    bool finished() const { return finished_; }
    bool failed() const { return failed_; }
    uint64_t end_counter() const { return end_; }

    // The figures so far: the first set's counter (0 before it), the
    // packets sent, the file's sets in them and the zeros that fill the
    // last, their UDP payloads and what they took on the wire, and the
    // seconds from the first send to the last.
    uint64_t first_counter() const { return first_; }
    uint64_t packets() const { return packets_; }
    uint64_t sets() const { return sets_sent_; }
    uint64_t zeros() const { return zeros_; }
    uint64_t payload() const { return payload_; }
    uint64_t wire() const { return wire_; }
    double seconds() const { return seconds_; }

    // Why the thread ended early: a send that failed; "" otherwise.
    const std::string &error() const { return error_; }

  private:
    void run(const std::atomic<bool> &stop);
    unsigned pack(unsigned count, uint64_t counter, bool *last);
    void send(unsigned count);

    const int socket_;
    const PlayFile &file_;
    Pacing &pacing_;
    const unsigned mask_;
    const size_t sets_, packet_bytes_;
    const uint64_t repeat_;
    uint64_t round_, set_;          // the next set: the file's round and its set in it
    std::vector<uint8_t> buffer_;   // kSendBatch packets
    std::thread thread_;
    std::atomic<bool> finished_, failed_;
    std::atomic<uint64_t> first_, end_, packets_, sets_sent_, zeros_, payload_, wire_;
    std::atomic<double> seconds_;
    std::string error_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_NET_SENDER_H__ */
