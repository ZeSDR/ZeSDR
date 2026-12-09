/*
 * pacing.h: the board's announced space and its counter, the send's pace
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
 * The pace of a play (REQ-IQ-006), between the receive thread, which hears
 * the board's announcements, and the sender's thread, which asks before it
 * sends. Every header of the IQ stream that the board sends, the header
 * alone it sends every stream_idle milliseconds while it sends nothing else
 * among them, carries the ring's free space (`free_kb`, in IQ_FREE_UNIT
 * bytes) and the board's sample counter. An announcement is taken when its
 * counter is newer than the last one's, as the Python library's IQ.heard:
 * the space is what it announces less what was sent kOnTheWaySeconds
 * before it was heard, which may not have reached the ring yet; from then
 * on every packet that is sent is taken off it. Its counter, with the time
 * it was heard and the rate, tells the board's counter now.
 *
 * A packet goes when three things let it: the space holds it; its counter
 * is at most `lead` seconds ahead of the board's counter now, the first
 * set `lead` ahead of the first announcement of a transmit that runs; and
 * the send's own clock, which lets sets go at kPlayPace times the rate, a
 * batch at most at once. So the packets leave at the samples' rate, in
 * batches, and a send that fell behind (the thread not scheduled for a
 * while) catches up a little faster than the rate, not as one burst into
 * a link slower than this computer's, whose switch would drop it. The
 * waits are told apart: a wait for space is counted.
 */

#ifndef __ZESDR_PLAY_PLAY_PACING_PACING_H__
#define __ZESDR_PLAY_PLAY_PACING_PACING_H__

#include <atomic>
#include <chrono>
#include <condition_variable>
#include <cstddef>
#include <cstdint>
#include <deque>
#include <mutex>
#include <utility>

namespace record {

class Pacing {
  public:
    // `rate` the board's instants a second, `lead` seconds.
    Pacing(double rate, double lead);

    // An announcement heard now: a header's `counter` and `free_kb`, taken
    // when its counter is newer than the last one taken. The receive
    // thread's.
    void heard(uint64_t counter, uint16_t free_kb);

    // The first set's counter, `lead` ahead of the board's counter once an
    // announcement of a transmit that runs (some space) was heard; waits
    // for one. False when `stop` comes first.
    bool first(const std::atomic<bool> &stop, uint64_t *counter);

    // How many packets of `bytes` each, of `sets` sets from `counter` on,
    // may go now, at most `most`: waits until one may, their bytes then
    // taken off the space. 0 when `stop` comes first.
    unsigned take(size_t bytes, uint64_t counter, uint32_t sets, unsigned most, const std::atomic<bool> &stop);

    // The newest counter announced, 0 before any; the waits for space.
    uint64_t announced() const;
    uint64_t waits() const { return waits_; }

  private:
    typedef std::chrono::steady_clock Clock;

    double board_counter(Clock::time_point now) const;
    void forget_sent(Clock::time_point now);

    const double rate_, lead_;
    mutable std::mutex mutex_;
    std::condition_variable changed_;
    bool heard_, running_;          // an announcement taken; one with space
    uint64_t newest_;               // its counter
    Clock::time_point when_;        // when it was heard
    int64_t space_;                 // bytes that may be sent
    std::deque<std::pair<Clock::time_point, size_t> > sent_;   // bytes sent, and when
    bool started_;                  // the send's clock runs
    double credit_;                 // the sets it lets go now
    Clock::time_point credited_;    // as of then
    std::atomic<uint64_t> waits_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_PLAY_PACING_PACING_H__ */
