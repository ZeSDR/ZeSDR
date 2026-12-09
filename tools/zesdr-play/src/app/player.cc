/*
 * player.cc: a play: the file, its pace and its sender together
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

#include "app/player.h"

#include <stdexcept>

#include "net/packet.h"

namespace record {

Player::Player(const Settings &settings)
    : settings_(settings.play), file_(settings.play.file),
      pacing_(new Pacing(settings.record.rate, settings.play.lead)), halt_(false), sets_(0), counted_(false),
      counts_()
{
    file_.check(settings.record.rate, static_cast<unsigned>(__builtin_popcount(settings.play.channels)));
}

Player::~Player()
{
    halt_ = true;
}

void Player::ready(size_t sets, ReadCounts read_counts)
{
    sets_ = sets;
    read_counts_ = std::move(read_counts);
}

void Player::start(int socket)
{
    sender_.reset(new Sender(socket, file_, *pacing_, settings_.channels, sets_, settings_.repeat));
    sender_->start(halt_);
}

void Player::heard(const uint8_t *datagram, uint32_t length)
{
    // Every header of the IQ stream's samples, the header alone among
    // them, is an announcement.
    Header header;
    if (Header::parse(datagram, length, &header) && header.type == PACKET_TYPE_IQ_SAMPLES)
        pacing_->heard(header.counter, header.free_kb);
}

bool Player::done() const
{
    return sender_ && sender_->finished() && pacing_->announced() >= sender_->end_counter();
}

std::string Player::finish()
{
    // The sender stopped and waited for.
    halt_ = true;
    if (sender_)
        sender_->join();
    std::string failed = sender_ ? sender_->error() : "";

    // The stream's counts, transmit switched off first.
    if (read_counts_) {
        try {
            counts_ = read_counts_();
            counted_ = true;
        } catch (const std::exception &e) {
            if (failed.empty())
                failed = std::string("the stream's counts: ") + e.what();
        }
    }
    return failed.empty() ? failed : "playing " + file_.path() + ": " + failed;
}

PlayTotals Player::totals() const
{
    PlayTotals t;
    t.file = file_.path();
    t.kind = file_.kind();
    t.channels = settings_.channels;
    t.first_counter = sender_ ? sender_->first_counter() : 0;
    t.sets = sender_ ? sender_->sets() : 0;
    t.zeros = sender_ ? sender_->zeros() : 0;
    t.packets = packets();
    t.payload = sender_ ? sender_->payload() : 0;
    t.wire = wire();
    t.seconds = seconds();
    t.waits = waits();
    t.counted = counted_;
    t.played = counts_.played;
    t.late = counts_.late;
    t.overflowing = counts_.overflowing;
    t.refused = counts_.refused;
    t.flushed = counts_.flushed;
    return t;
}

}  // namespace record
