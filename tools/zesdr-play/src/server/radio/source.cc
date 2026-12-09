/*
 * source.cc: the take's source started, its slot pointed at the tool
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

#include "server/radio/source.h"

#include <arpa/inet.h>

#include <algorithm>
#include <stdexcept>

#include "iq_format.h"
#include "net/packet.h"
#include "server/radio/band_plan.h"
#include "util/config.h"
#include "zesdr_constants.h"

namespace record {

namespace pb = zesdr::v1;

// Whether `address` is a dotted IPv4 address.
static bool is_ipv4(const std::string &address)
{
    in_addr parsed;
    return inet_pton(AF_INET, address.c_str(), &parsed) == 1;
}

pb::Response Source::request(const pb::ClientMessage &message, const std::atomic<bool> &stop)
{
    return lease_.request(message, &stop);
}

void Source::undo_with(const pb::ClientMessage &message)
{
    undo_.push_back(message);
}

std::string Source::point(unsigned slot, uint16_t board_port, uint16_t port, const std::string &peer,
                          const TakeFrom &take_from, const std::atomic<bool> &stop)
{
    // The slot sent to this computer as the server sees it; its switching
    // off noted once it is bound.
    pb::ClientMessage bind;
    pb::SlotEthernetRequest *ethernet = bind.mutable_slot_ethernet();
    ethernet->set_slot(slot);
    ethernet->set_port(board_port);
    ethernet->set_remote_port(port);
    ethernet->set_to_client(true);
    const pb::Slot reply = request(bind, stop).slot_ethernet();
    pb::ClientMessage off;
    off.mutable_slot_off()->set_slot(slot);
    undo_with(off);

    // Its datagrams taken from the board's IPv4 address alone: the slot's
    // reply first, then the connection's peer.
    std::string board;
    for (const std::string &address : {reply.board(), peer})
        if (board.empty() && is_ipv4(address))
            board = address;
    if (board.empty())
        throw std::runtime_error("no IPv4 address of the board is known ('" + reply.board() + "', '" + peer +
                                 "'): slot " + std::to_string(slot) + " cannot send to this computer from the board alone");
    if (!reply.port() || reply.port() > UINT16_MAX)
        throw std::runtime_error("slot " + std::to_string(slot) + " was bound to no port");
    take_from(board, static_cast<uint16_t>(reply.port()));
    return std::to_string(slot) + " from " + board + " port " + std::to_string(reply.port());
}

// The request `on`, and `off`, which switches it off, noted once `on`
// succeeded.
void Source::switch_on(const pb::ClientMessage &on, const pb::ClientMessage &off, const std::atomic<bool> &stop)
{
    request(on, stop);
    undo_with(off);
}

void Source::start_stream(const Settings &settings, const std::atomic<bool> &stop)
{
    // The channels: [record] channels, else every one of the mode, in 1R1T
    // its receive channel.
    unsigned channels = settings.record.channels;
    if (!channels)
        channels = settings.radio.mode == kMode1r1t ? 1u << (settings.radio.rx.channel - 1) : (1u << IQ_CHANNELS_MAX) - 1;

    // As many sets a packet as the SDR's MTU lets slot 1 carry.
    const size_t sets = iq_sets_in(sdr_mtu_, channels);
    if (!sets)
        throw std::runtime_error("an SDR MTU of " + std::to_string(sdr_mtu_) + " bytes carries no packet of samples");

    // Receive on.
    pb::ClientMessage rx, off;
    rx.mutable_stream_rx()->set_channels(channels);
    rx.mutable_stream_rx()->set_sets(static_cast<uint32_t>(sets));
    off.mutable_stream_rx()->set_channels(0);
    switch_on(rx, off, stop);
}

void Source::begin_play(const Settings &settings, const std::atomic<bool> &stop)
{
    // The stream's counts before the play, and its idle time with them.
    pb::ClientMessage get;
    get.mutable_stream_get();
    before_ = request(get, stop).stream_get();

    // The board's announcements while it sends nothing else, the idle time
    // before put back at the end.
    pb::ClientMessage idle, back;
    idle.mutable_stream_idle()->set_ms(kPlayIdleMs);
    back.mutable_stream_idle()->set_ms(before_.idle_ms());
    switch_on(idle, back, stop);

    // With a take beside it, full duplex (REQ-IQ-005), before receive.
    if (!settings.records())
        return;
    pb::ClientMessage duplex, simplex;
    duplex.mutable_stream_duplex()->set_on(true);
    simplex.mutable_stream_duplex()->set_on(false);
    switch_on(duplex, simplex, stop);
}

StreamCounts Source::end_play()
{
    // Transmit off, its undoing spent: what the ring held is flushed.
    for (auto it = undo_.begin(); it != undo_.end(); ++it)
        if (it->has_stream_tx()) {
            const pb::ClientMessage off = *it;
            undo_.erase(it);
            lease_.request(off);
            break;
        }

    // The counts now, less those before, each a 32-bit count that wraps.
    pb::ClientMessage get;
    get.mutable_stream_get();
    const pb::StreamReply after = lease_.request(get).stream_get();
    const auto since = [](uint32_t now, uint32_t then) { return static_cast<uint64_t>(static_cast<uint32_t>(now - then)); };
    StreamCounts counts;
    counts.played = since(after.tx_packets(), before_.tx_packets());
    counts.late = since(after.tx_late(), before_.tx_late());
    counts.overflowing = since(after.tx_overflow(), before_.tx_overflow());
    counts.refused = since(after.tx_unknown(), before_.tx_unknown()) + since(after.tx_disabled(), before_.tx_disabled());
    counts.flushed = since(after.tx_flushed(), before_.tx_flushed());
    return counts;
}

// The receive settings as the chip has them (rx_get): the LO where
// `tuned`, then the rate, the gain on each channel and the bandwidth.
ReceiveDescription Source::receive(bool tuned, const std::atomic<bool> &stop)
{
    ReceiveDescription rx{0, 0, {}, 0};
    pb::ClientMessage get;
    if (tuned) {
        get.mutable_rx_get()->set_setting(pb::SETTING_LO);
        rx.lo = request(get, stop).rx_get().lo_hz();
    }
    get.mutable_rx_get()->set_setting(pb::SETTING_RATE);
    rx.rate = request(get, stop).rx_get().rate_hz();
    get.mutable_rx_get()->set_setting(pb::SETTING_GAIN);
    const pb::RadioReply gain = request(get, stop).rx_get();
    get.mutable_rx_get()->set_setting(pb::SETTING_BANDWIDTH);
    rx.bandwidth = request(get, stop).rx_get().bandwidth_hz();
    if (gain.gain_mdb().empty())
        throw std::runtime_error("the server reported no receive gain");
    rx.gain_mdb.assign(gain.gain_mdb().begin(), gain.gain_mdb().end());
    return rx;
}

void Source::start_downmixers(const Settings &settings, const std::atomic<bool> &stop)
{
    // Each downmixer set, its switching off noted; the last reply holds
    // every downmixer as the board took it.
    pb::DownmixReply reply;
    for (const auto &each : settings.downmix) {
        pb::ClientMessage set;
        pb::DownmixSetRequest *d = set.mutable_downmix_set();
        d->set_downmixer(each.first);
        d->set_channel(each.second.channel == "rx1" ? pb::CHANNEL_RX1 : pb::CHANNEL_RX2);
        d->set_frequency_hz(static_cast<int64_t>(each.second.offset));
        d->set_decimation(each.second.decimation);
        reply = request(set, stop).downmix_set();
        pb::ClientMessage off;
        off.mutable_downmix_off()->set_downmixer(each.first);
        undo_with(off);
    }

    // Receive on once every downmixer is set, so that the first packet
    // carries them all: the downmixers take a running receiver's samples,
    // and their requests do not switch it on (the downmixers'
    // walk-through); off again at the end.
    pb::ClientMessage rx, rx_off;
    rx.mutable_enable_set()->set_word(pb::ENABLE_WORD_RX);
    rx_off.mutable_enable_set()->set_word(pb::ENABLE_WORD_OFF);
    switch_on(rx, rx_off, stop);

    // Each one's name and text, and its offset as the board's step made it
    // (ARCH-124).
    std::map<int, DownmixerDescription> described;
    for (const auto &each : settings.downmix) {
        const auto &all = reply.downmixers();
        const auto it = std::find_if(all.begin(), all.end(),
                                     [&each](const pb::Downmixer &d) { return d.downmixer() == each.first; });
        if (it == all.end() || !it->has_frequency())
            throw std::runtime_error("the server reported no offset of downmixer " + std::to_string(each.first));
        described[static_cast<int>(each.first)] = {each.second.name, each.second.text, it->frequency()};
    }

    // The receive settings beside them.
    downmix_ = DownmixDescription{receive(true, stop), described, settings.signals};
}

void Source::tune_bands(const Settings &settings, unsigned fft_size, unsigned sdr_mtu, const std::atomic<bool> &stop,
                        pb::ClientMessage *start)
{
    // The plan's settings, before anything is changed.
    const BandPlan plan = BandPlan::of(settings.spectrum, settings.radio.rate);
    const ScanSettings scan = plan.settings(fft_size, sdr_mtu);
    pb::SpectrumStartRequest *s = start->mutable_spectrum_start();
    s->set_bands(scan.bands);
    s->set_dwell(scan.dwell);
    s->set_delay(scan.delay);
    s->set_scan_wait(scan.scan_wait);
    s->mutable_blocks()->set_start(scan.block_start);
    s->mutable_blocks()->set_size(scan.block_size);
    s->mutable_blocks()->set_count(scan.block_count);
    s->mutable_blocks()->set_width(scan.width);

    // The receive settings, its rate the plan's, kept with the plan for the
    // take's description (ARCH-123).
    const ReceiveDescription rx = receive(false, stop);
    if (rx.rate != static_cast<uint64_t>(settings.radio.rate))
        throw std::runtime_error("the plan is for " + std::to_string(static_cast<uint64_t>(settings.radio.rate)) +
                                 " Hz, the receiver runs at " + std::to_string(rx.rate) + " Hz");
    scan_ = ScanDescription{plan, scan, rx, settings.signals};

    // The bands: one is the receive LO, more hop through the fast-lock
    // profiles, band k on profile k.
    for (size_t k = 0; k < plan.bands(); ++k) {
        pb::ClientMessage band;
        if (plan.bands() == 1) {
            band.mutable_rx_set()->set_setting(pb::SETTING_LO);
            band.mutable_rx_set()->set_hz(plan.los()[k]);
        } else {
            band.mutable_fastlock()->set_slot(static_cast<uint32_t>(k));
            band.mutable_fastlock()->set_hz(plan.los()[k]);
        }
        request(band, stop);
    }
}

std::string Source::start(const Settings &settings, uint16_t port, const std::string &peer, const TakeFrom &take_from,
                          const std::atomic<bool> &stop)
{
    // The SDR's MTU, which every source's packets are sized by.
    pb::ClientMessage net;
    net.mutable_net_get();
    sdr_mtu_ = request(net, stop).net_get().sdr_mtu();
    const std::string &source = settings.record.source;

    // The IQ stream, received, played or both: slot 1, the play's
    // announcements and full duplex, receive, then transmit.
    if (source == kSourceIq || settings.play.given) {
        const std::string slot = point(ZESDR_IQ_SLOT, ZESDR_IQ_BOARD_PORT, port, peer, take_from, stop);
        if (settings.play.given)
            begin_play(settings, stop);
        if (source == kSourceIq)
            start_stream(settings, stop);
        if (settings.play.given) {
            pb::ClientMessage tx, off;
            tx.mutable_stream_tx()->set_on(true);
            off.mutable_stream_tx()->set_on(false);
            switch_on(tx, off, stop);
        }
        return slot;
    }

    // The downmixers: their slot, then each downmixer.
    if (source == kSourceDownmix) {
        pb::ClientMessage get;
        get.mutable_downmix_get();
        const std::string slot = point(request(get, stop).downmix_get().slot(), ZESDR_DOWNMIX_BOARD_PORT, port, peer,
                                       take_from, stop);
        start_downmixers(settings, stop);
        return slot;
    }

    // The scan: its settings and bands, slot 3, then the scan, its stop
    // noted.
    pb::ClientMessage get;
    get.mutable_spectrum_get();
    const unsigned fft_size = request(get, stop).spectrum_get().fft_size();
    pb::ClientMessage scan;
    tune_bands(settings, fft_size, sdr_mtu_, stop, &scan);
    const std::string slot = point(ZESDR_SPECTRUM_SLOT, ZESDR_SPECTRUM_BOARD_PORT, port, peer, take_from, stop);
    request(scan, stop);
    pb::ClientMessage off;
    off.mutable_spectrum_stop();
    undo_with(off);
    return slot;
}

void Source::stop()
{
    // Every step undone, the last first, none skipped for a failure before
    // it; the first failure thrown after.
    std::string failed;
    while (!undo_.empty()) {
        const pb::ClientMessage message = undo_.back();
        undo_.pop_back();
        try {
            lease_.request(message);
        } catch (const std::exception &e) {
            if (failed.empty())
                failed = e.what();
        }
    }
    if (!failed.empty())
        throw std::runtime_error("switching the source off failed: " + failed);
}

}  // namespace record
