/*
 * pacing.cc: the board's announced space and its counter, the send's pace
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

#include "play/pacing/pacing.h"

#include <algorithm>
#include <cmath>

#include "iq_format.h"
#include "util/config.h"

namespace record {

// The longest a wait goes without looking at its stop: an announcement's
// period.
const std::chrono::milliseconds kPacingPoll(kPlayIdleMs);

// A steady clock's span in seconds, and seconds as its span.
static double seconds(std::chrono::steady_clock::duration span)
{
    return std::chrono::duration<double>(span).count();
}
static std::chrono::steady_clock::duration duration(double seconds)
{
    return std::chrono::duration_cast<std::chrono::steady_clock::duration>(std::chrono::duration<double>(seconds));
}

Pacing::Pacing(double rate, double lead)
    : rate_(rate), lead_(lead), heard_(false), running_(false), newest_(0), space_(0), started_(false), credit_(0),
      waits_(0)
{
}

// The board's counter at `now`, from the newest announcement.
double Pacing::board_counter(Clock::time_point now) const
{
    return newest_ + seconds(now - when_) * rate_;
}

// What was sent before kOnTheWaySeconds ago forgotten: an announcement
// heard from now on has it in the ring.
void Pacing::forget_sent(Clock::time_point now)
{
    const Clock::time_point before = now - duration(kOnTheWaySeconds);
    while (!sent_.empty() && sent_.front().first < before)
        sent_.pop_front();
}

void Pacing::heard(uint64_t counter, uint16_t free_kb)
{
    // A newer announcement alone: a take plays within one run of the
    // time base, whose counter only grows.
    {
        std::lock_guard<std::mutex> lock(mutex_);
        if (heard_ && counter <= newest_)
            return;
        const Clock::time_point now = Clock::now();
        heard_ = true;
        running_ = running_ || free_kb > 0;
        newest_ = counter;
        when_ = now;

        // Its space, less what may still be on its way to the ring.
        forget_sent(now);
        space_ = static_cast<int64_t>(free_kb) * IQ_FREE_UNIT;
        for (const auto &one : sent_)
            space_ -= static_cast<int64_t>(one.second);
    }
    changed_.notify_all();
}

bool Pacing::first(const std::atomic<bool> &stop, uint64_t *counter)
{
    // An announcement of a transmit that runs, waited for; then `lead`
    // ahead of the board's counter now.
    std::unique_lock<std::mutex> lock(mutex_);
    while (!running_) {
        if (stop)
            return false;
        changed_.wait_for(lock, kPacingPoll);
    }
    *counter = static_cast<uint64_t>(std::llround(board_counter(Clock::now()) + lead_ * rate_));
    return true;
}

unsigned Pacing::take(size_t bytes, uint64_t counter, uint32_t sets, unsigned most, const std::atomic<bool> &stop)
{
    std::unique_lock<std::mutex> lock(mutex_);
    bool counted = false;
    while (!stop) {
        // The packets the space holds, and those within the lead.
        const Clock::time_point now = Clock::now();
        const int64_t size = static_cast<int64_t>(bytes);
        const unsigned by_space = space_ >= size ? static_cast<unsigned>(std::min<int64_t>(most, space_ / size)) : 0;
        const double ahead = board_counter(now) + lead_ * rate_ - static_cast<double>(counter);
        const unsigned by_time = ahead >= 0 ? static_cast<unsigned>(std::min<double>(most, ahead / sets + 1)) : 0;

        // And those the send's own clock lets go: sets at kPlayPace times
        // the rate, a batch of them at most at once.
        const double batch = static_cast<double>(most) * sets;
        credit_ = started_ ? std::min(batch, credit_ + seconds(now - credited_) * rate_ * kPlayPace) : batch;
        started_ = true;
        credited_ = now;
        const unsigned by_pace = static_cast<unsigned>(credit_ / sets);

        // As many as all three allow, taken off the space and the credit
        // and noted as sent.
        const unsigned n = std::min(std::min(by_space, by_time), by_pace);
        if (n) {
            space_ -= n * size;
            credit_ -= static_cast<double>(n) * sets;
            forget_sent(now);
            sent_.emplace_back(now, n * bytes);
            return n;
        }

        // A wait: for space (counted once, until an announcement), or
        // until the packet's instant comes within the lead and the clock
        // lets it go; looking at the stop meanwhile.
        if (!by_space && !counted) {
            ++waits_;
            counted = true;
        }
        double wait = 0;
        if (!by_time)
            wait = -ahead / rate_;
        if (!by_pace)
            wait = std::max(wait, (sets - credit_) / (rate_ * kPlayPace));
        changed_.wait_until(lock, std::min(now + kPacingPoll, now + duration(wait)));
    }
    return 0;
}

uint64_t Pacing::announced() const
{
    std::lock_guard<std::mutex> lock(mutex_);
    return newest_;
}

}  // namespace record
