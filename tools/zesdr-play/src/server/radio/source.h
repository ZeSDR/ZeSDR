/*
 * source.h: the take's source started, its slot pointed at the tool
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
 * What [record] source names, started with the requests the Python
 * library sends for the same steps, and stopped at the end:
 *   - "iq", the IQ stream (host/zesdr_client/iq.py): the SDR's MTU read,
 *     slot 1 pointed at the tool's port, receive switched on for
 *     [record] channels, as many sets a packet as the MTU lets slot 1
 *     carry;
 *   - [play], on the IQ stream too (iq.py's stream_idle, stream_duplex and
 *     stream_tx): slot 1 pointed, the stream's counts read, its header
 *     alone asked for every kPlayIdleMs while it sends nothing else (the
 *     board's announcements, REQ-IQ-006), with [record] full duplex on
 *     before receive starts, so that receive follows transmit from its
 *     first packet (REQ-IQ-005), and last transmit on; at the play's end
 *     transmit off, its ring flushed, and the counts read again;
 *   - "downmix", the downmixers (downmix.py): the MTU and their slot read,
 *     the slot pointed, each downmixer of [downmix.<name>] set, then the
 *     receive LO, rate, gain and bandwidth read for the take's description
 *     with each downmixer's offset as the board took it (ARCH-124);
 *   - "spectrum", the scan (spectrum.py): the MTU and the FFT's size read
 *     and the plan's settings made of them before anything changes, the
 *     receive rate checked against the plan's, the receive gain and
 *     bandwidth read for the take's description (ARCH-123), the bands'
 *     LOs set (one band the receive LO, more the fast-lock profiles),
 *     slot 3 pointed, the scan started.
 * A slot is pointed with slot_ethernet's to_client: this computer as the
 * server's connection sees it (slots.py); the socket then takes the
 * slot's datagrams from the board's IPv4 address and the slot's port
 * alone (a stream takes packets only from the one remote it
 * was given). Each step that needs undoing is noted as it succeeds, and
 * stop() undoes them, the last first.
 */

#ifndef __ZESDR_PLAY_SERVER_RADIO_SOURCE_H__
#define __ZESDR_PLAY_SERVER_RADIO_SOURCE_H__

#include <atomic>
#include <cstdint>
#include <functional>
#include <optional>
#include <string>
#include <vector>

#include "metadata/description.h"
#include "server/session/lease.h"
#include "settings/settings.h"
#include "zesdr.pb.h"

namespace record {

// What the IQ stream did with a play's packets, from its counts
// (stream_get) at the play's end less those before it: played to their
// last set, late, overflowing the ring, refused (not a sound packet, or
// sent while transmit did not run) and flushed at transmit's end.
struct StreamCounts {
    uint64_t played, late, overflowing, refused, flushed;
};

class Source {
  public:
    // Where the slot's datagrams are taken from: the board's IPv4 address
    // and the slot's port.
    typedef std::function<void(const std::string &address, uint16_t port)> TakeFrom;

    explicit Source(Lease &lease) : lease_(lease), sdr_mtu_(0) {}

    // Starts [record] source of `settings`, its slot pointed at this
    // computer's `port`, `take_from` told where its datagrams come from,
    // the board's address from the slot's reply, else `peer` (the
    // connection's); `stop` cancels a step under way. Returns how the start
    // shows the slot. Throws ServerError for a step the server refuses,
    // Stopped for a stop, std::runtime_error otherwise; what was started
    // stays noted for stop().
    std::string start(const Settings &settings, uint16_t port, const std::string &peer, const TakeFrom &take_from,
                      const std::atomic<bool> &stop);

    // The SDR's MTU, as start() read it.
    unsigned sdr_mtu() const { return sdr_mtu_; }

    // The scan as start() set it up, for the take's description; null
    // for another source.
    const ScanDescription *scan() const { return scan_ ? &*scan_ : nullptr; }

    // The downmixers as start() set them up, for the take's description;
    // null for another source.
    const DownmixDescription *downmix() const { return downmix_ ? &*downmix_ : nullptr; }

    // The play's end: transmit off, which flushes the ring, then the
    // stream's counts read. Throws ServerError or std::runtime_error.
    StreamCounts end_play();

    // Switches off what start() switched on, the last first. Throws the
    // first failure once every step was tried.
    void stop();

  private:
    zesdr::v1::Response request(const zesdr::v1::ClientMessage &message, const std::atomic<bool> &stop);
    void undo_with(const zesdr::v1::ClientMessage &message);
    std::string point(unsigned slot, uint16_t board_port, uint16_t port, const std::string &peer,
                      const TakeFrom &take_from, const std::atomic<bool> &stop);
    void start_stream(const Settings &settings, const std::atomic<bool> &stop);
    void begin_play(const Settings &settings, const std::atomic<bool> &stop);
    void switch_on(const zesdr::v1::ClientMessage &on, const zesdr::v1::ClientMessage &off,
                   const std::atomic<bool> &stop);
    void start_downmixers(const Settings &settings, const std::atomic<bool> &stop);
    ReceiveDescription receive(bool tuned, const std::atomic<bool> &stop);
    void tune_bands(const Settings &settings, unsigned fft_size, unsigned sdr_mtu, const std::atomic<bool> &stop,
                    zesdr::v1::ClientMessage *start);

    Lease &lease_;
    std::vector<zesdr::v1::ClientMessage> undo_;   // what switches off each step, in the steps' order
    unsigned sdr_mtu_;
    zesdr::v1::StreamReply before_;                // the stream's counts before a play
    std::optional<ScanDescription> scan_;          // the scan set up, with source "spectrum"
    std::optional<DownmixDescription> downmix_;    // the downmixers set up, with source "downmix"
};

}  // namespace record

#endif /* __ZESDR_PLAY_SERVER_RADIO_SOURCE_H__ */
