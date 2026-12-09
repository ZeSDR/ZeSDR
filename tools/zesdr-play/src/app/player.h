/*
 * player.h: a play: the file, its pace and its sender together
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
 * The play of [play]'s file on the board's transmitter (REQ-HOST-006): the
 * file opened and checked against the settings before any socket is
 * (play/file/play_file.h), then, once the server's client has the SDR's
 * MTU and has switched transmit on (app/server_take.h), the sender's
 * thread (net/sender.h) on the receiver's socket, paced by the board's
 * announcements (play/pacing/pacing.h), which the receive thread hands to
 * heard() as each datagram comes. The play is done when every packet was
 * sent and the board's announced counter has passed the last; at its end
 * the sender is stopped and the stream's counts read from the server:
 * played, late, overflowing, refused, flushed.
 */

#ifndef __ZESDR_PLAY_APP_PLAYER_H__
#define __ZESDR_PLAY_APP_PLAYER_H__

#include <atomic>
#include <cstddef>
#include <cstdint>
#include <functional>
#include <memory>
#include <string>

#include "metadata/description.h"
#include "net/sender.h"
#include "play/file/play_file.h"
#include "play/pacing/pacing.h"
#include "server/radio/source.h"
#include "settings/settings.h"

namespace record {

class Player {
  public:
    // [play]'s file opened and checked against the settings' rate and
    // transmit's channels; throws std::runtime_error naming what is wrong.
    explicit Player(const Settings &settings);

    // The sender stopped and joined, where it runs.
    ~Player();

    Player(const Player &) = delete;
    Player &operator=(const Player &) = delete;

    // The packets' sets, as many as the SDR's MTU lets slot 1 carry, and
    // how the stream's counts are read at the end (the server's client's,
    // Source::end_play).
    typedef std::function<StreamCounts()> ReadCounts;
    void ready(size_t sets, ReadCounts read_counts);

    // The sender's thread started on the connected `socket`.
    void start(int socket);

    // A datagram the receive thread took: a header of the IQ stream heard
    // as the board's announcement.
    void heard(const uint8_t *datagram, uint32_t length);

    // Whether every packet was sent and the board has announced a counter
    // behind the last; whether a send failed.
    bool done() const;
    bool failed() const { return sender_ && sender_->failed(); }

    // The end: the sender stopped and joined, then the stream's counts
    // read. Returns what failed, a send or the counts' read; "" for
    // nothing.
    std::string finish();

    // The figures so far: the seconds from the first packet sent to the
    // last, the packets sent, their bytes on the wire, the waits for space.
    double seconds() const { return sender_ ? sender_->seconds() : 0; }
    uint64_t packets() const { return sender_ ? sender_->packets() : 0; }
    uint64_t wire() const { return sender_ ? sender_->wire() : 0; }
    uint64_t waits() const { return pacing_->waits(); }

    const PlayFile &file() const { return file_; }

    // The play's figures for the description and the summary, once
    // finish() has run.
    PlayTotals totals() const;

  private:
    const PlaySettings settings_;
    PlayFile file_;
    std::unique_ptr<Pacing> pacing_;
    std::atomic<bool> halt_;        // the sender's stop, which outlives it
    std::unique_ptr<Sender> sender_;
    size_t sets_;
    ReadCounts read_counts_;
    bool counted_;
    StreamCounts counts_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_APP_PLAYER_H__ */
