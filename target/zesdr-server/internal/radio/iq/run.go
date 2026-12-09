//
// run.go: a WAV file sent, received, or both in full duplex
//
// Copyright (c) 2026 Milosch Meriac <meriac@bitqan.ae>
//    developed at Bitqan Systems Design (bitqan.ae)
//         From Idea to Manufacturable Product
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0
//

// A run takes the stream for its time: the receive set it needs committed
// at once and given back after it; the file sent a packet's worth at a
// time, from its counter or at once; the sets received; then what the
// stream did with every packet sent, from its counts, as an expired
// packet has no receive packet. Before anything is sent or received the
// directions the run needs are on and settled (REQ-RAD-008).

package iq

import (
	"context"
	"fmt"
	"syscall"
	"time"

	"zesdr-server/api"
	"zesdr-server/internal/config"
	"zesdr-server/internal/control"
	"zesdr-server/internal/radio/chip"
	radionet "zesdr-server/internal/radio/net"
	"zesdr-server/internal/radio/port"
	"zesdr-server/internal/regs"
)

const (
	// settleDefault is a run's settle time when the request names none,
	// settleMax its largest.
	settleDefault, settleMax = 10 * time.Millisecond, 2 * time.Second
	// loopSlack is a run's time beyond its own sets.
	loopSlack = time.Second
	// aheadMax bounds `at` ahead of the sample counter, in seconds.
	aheadMax = 10
	// accountPoll is how often the stream's counts are looked at.
	accountPoll = time.Millisecond
)

// run is one run's channels, samples and counter.
type run struct {
	txMask, rxMask uint32
	tx             []complex64
	txSets         int
	rx             []complex64
	rxSets         int
	at             uint64
	rate           uint32
}

// outcome is what a run did: the packets sent, what was received.
type outcome struct {
	txPackets uint32
	rx        received
}

// transfer runs a WAV transfer for call: the file sent (sent, on txMask's
// channels, as many as the file holds; 0: the file's), received (receive,
// rxSets sets on rxMask's channels, rxSets ignored with a file sent), or
// both in full duplex, the sets received written into a file at rate (0:
// the sample rate). Needs init and slot 1 bound to Linux. Returns the
// reply, or the reply's error.
func (s *stream) transfer(call *control.Call, sent []byte, txMask uint32, receive bool, rxMask uint32,
	rxSets int, at uint64, settle *uint32, rate uint32) (*api.WavReply, error) {
	// The radio, slot 1, the sample rate.
	ctx := call.Context()
	c := s.p.Chip()
	if !c.Initialized() {
		return nil, port.Failure(chip.ErrNotInitialized)
	}
	slotPort, bound := radionet.LinuxPort(s.p.Blocks(), regs.SlotIq)
	if !bound {
		return nil, control.Fail(api.Error_FAILED_PRECONDITION, syscall.ENOTCONN,
			"slot %d is not bound for Linux: slot %d linux PORT first", regs.SlotIq, regs.SlotIq)
	}
	sampleRate, err := c.SampleRate(chip.RX)
	if err != nil {
		return nil, port.Failure(err)
	}

	// The run's words: the file to send, its channels, the receive's.
	r := run{at: at, rate: sampleRate, rxMask: rxMask, rxSets: rxSets}
	if err := r.words(sent, txMask, receive); err != nil {
		return nil, err
	}
	wait, err := settleOf(settle)
	if err != nil {
		return nil, err
	}
	if rate > config.IqWavRateMax {
		return nil, port.Invalid("rate_hz %d: the file's header takes 1 to %d", rate, config.IqWavRateMax)
	}
	if !r.atAllowed(s.counter()) {
		return nil, port.Invalid("at %d is more than %d s ahead of the sample counter", at, aheadMax)
	}

	// Settled, then the run, then the file received.
	waited, err := s.settle(ctx, r.rxMask != 0, r.txMask != 0, wait)
	if err != nil {
		return nil, port.Failure(err)
	}
	o, err := s.run(ctx, slotPort, &r)
	if err != nil {
		return nil, err
	}
	return r.reply(o, waited, rate), nil
}

// words takes the file to send, when there is one, and the channels:
// transmit's from the file (both of a file of two), receive's from
// transmit's in full duplex (receive with a file). Returns an argument's
// error.
func (r *run) words(sent []byte, txMask uint32, receive bool) error {
	// Receive alone: its channels, channel 1 by default.
	if sent == nil {
		if r.rxMask == 0 {
			r.rxMask = 1
		}
		return r.checkMasks()
	}

	// The file, its channels as many as the mask's.
	w, err := readWAV(sent)
	if err != nil {
		return port.Failure(err)
	}
	if w.sets() == 0 {
		return port.Invalid("the file holds no sample sets")
	}
	if txMask == 0 {
		txMask = 1<<w.channels - 1
	}
	if channelCount(txMask) != w.channels {
		return port.Invalid("the file holds %d IQ channels, channels %d are %d", w.channels, txMask, channelCount(txMask))
	}
	r.txMask, r.tx, r.txSets = txMask, w.samples, w.sets()

	// Full duplex: the sets received are the sets sent; transmit alone:
	// none.
	r.rxSets = 0
	if receive {
		if r.rxMask == 0 {
			r.rxMask = txMask
		}
		r.rxSets = r.txSets
	}
	return r.checkMasks()
}

// checkMasks refuses channels out of range, and receive's sets out of
// range.
func (r *run) checkMasks() error {
	if r.txMask > channelsMax || r.rxMask > channelsMax {
		return port.Invalid("channels %d and %d: 1 to %d", r.txMask, r.rxMask, channelsMax)
	}
	if r.rxMask != 0 && (r.rxSets < 1 || r.rxSets > wavSetsMax) {
		return port.Invalid("%d sets: 1 to %d", r.rxSets, wavSetsMax)
	}
	return nil
}

// settleOf returns the request's settle time: settleDefault when absent,
// at most settleMax.
func settleOf(us *uint32) (time.Duration, error) {
	if us == nil {
		return settleDefault, nil
	}
	d := time.Duration(*us) * time.Microsecond
	if d > settleMax {
		return 0, port.Invalid("a settle time of %d us: 0 to %d", *us, settleMax.Microseconds())
	}
	return d, nil
}

// atAllowed says whether the run's counter is at once, passed, or at most
// aheadMax seconds ahead of now.
func (r *run) atAllowed(now uint64) bool {
	return r.at <= now || r.at-now <= uint64(aheadMax)*uint64(r.rate)
}

// run runs r on the on-board link from slot 1's port: the receive set
// committed, the packets sent, the sets received, the packets accounted
// for; the receive set as it was afterwards. Returns what it did, or the
// reply's error.
func (s *stream) run(ctx context.Context, slotPort uint16, r *run) (outcome, error) {
	var o outcome
	l, err := openLink(s.p, slotPort)
	if err != nil {
		return o, port.Failure(err)
	}
	defer l.close()

	// The receive set for the run, given back after it.
	before := s.state()
	defer s.set(before.RxChannels, max(before.RxSets, 1), before.Duplex == on)
	rxN, duplex := channelCount(r.rxMask), r.txMask != 0 && r.rxMask != 0
	sets := before.RxSets
	if rxN != 0 && !duplex {
		sets = uint32(min(setsIn(l.payload, rxN), setsMax))
	}
	if err := s.set(r.rxMask, max(sets, 1), duplex); err != nil {
		return o, err
	}
	deadline := time.Now().Add(r.duration(s.counter()))
	r.rx = make([]complex64, r.rxSets*rxN)

	// Sent, received, then accounted for.
	if r.txMask != 0 {
		if o.txPackets, err = r.sendAll(l); err != nil {
			return o, port.Failure(err)
		}
	}
	if rxN != 0 {
		if o.rx, err = l.collect(ctx, r.rxMask, r.rx, r.rxSets, deadline); err != nil {
			return o, port.Failure(err)
		}
	}
	if o.txPackets != 0 {
		return o, s.accounted(ctx, before, o.txPackets, deadline)
	}
	return o, nil
}

// duration returns how long the run may take: its lead to `at`, its
// longest direction's sets, and loopSlack.
func (r *run) duration(now uint64) time.Duration {
	sets := uint64(max(r.rxSets, r.txSets))
	if r.at > now {
		sets += r.at - now
	}
	return loopSlack + time.Duration(sets*uint64(time.Second)/uint64(r.rate))
}

// sendAll sends the run's samples a packet's worth at a time, from `at`
// on, or each at once after the one before for `at` 0; in full duplex a
// packet holds no more than a receive packet can. Returns the packets
// sent, or the first error.
func (r *run) sendAll(l *link) (uint32, error) {
	n := channelCount(r.txMask)
	per := setsIn(l.payload, max(n, channelCount(r.rxMask)))
	var packets uint32
	for at := 0; at < r.txSets; at += per {
		sets := min(per, r.txSets-at)
		counter := uint64(0)
		if r.at != 0 {
			counter = r.at + uint64(at)
		}
		if err := l.send(counter, r.txMask, r.tx[at*n:], sets); err != nil {
			return packets, err
		}
		packets++
	}
	return packets, nil
}

// accounted waits, until deadline, for the stream's counts to account for
// the sent packets since before: played, expired, refused. Returns nil
// when all were played; else DEVICE_ERROR naming the count: EAGAIN for
// packets expired, EIO for any other.
func (s *stream) accounted(ctx context.Context, before *api.StreamReply, sent uint32, deadline time.Time) error {
	for {
		// The counts' moves, until all are seen or the deadline.
		now := s.state()
		played := now.TxPackets - before.TxPackets
		late := now.TxLate - before.TxLate
		unknown := now.TxUnknown - before.TxUnknown
		overflow := now.TxOverflow - before.TxOverflow
		disabled := now.TxDisabled - before.TxDisabled
		seen := uint64(played) + uint64(late) + uint64(unknown) + uint64(overflow) + uint64(disabled)
		if seen < uint64(sent) && time.Now().Before(deadline) && ctx.Err() == nil {
			time.Sleep(accountPoll)
			continue
		}

		// The first count that moved names the refusal.
		switch {
		case late != 0:
			return refusal(syscall.EAGAIN, "iq_tx_late: %d packets expired, their counter had passed", late)
		case unknown != 0:
			return refusal(syscall.EIO, "iq_tx_unknown: %d packets not taken", unknown)
		case overflow != 0:
			return refusal(syscall.EIO, "iq_tx_overflow: %d packets without room", overflow)
		case disabled != 0:
			return refusal(syscall.EIO, "iq_tx_disabled: %d packets while transmit was off", disabled)
		case seen < uint64(sent):
			return refusal(syscall.EIO, "iq_tx_packets: %d of %d packets played", played, sent)
		}
		return nil
	}
}

// reply returns the run's reply, with the received file at rate (0: the
// sample rate).
func (r *run) reply(o outcome, waited time.Duration, rate uint32) *api.WavReply {
	// The fields.
	reply := &api.WavReply{Counter: r.at, Sets: uint32(r.txSets), TxChannels: r.txMask, RxChannels: r.rxMask,
		RateHz: uint64(r.rate), SettleUs: uint32(waited.Microseconds()), TxPackets: o.txPackets,
		RxPackets: uint32(o.rx.packets), Gaps: o.rx.gaps}
	if r.rxMask == 0 {
		return reply
	}

	// The received sets, and their file.
	reply.Counter, reply.Sets = o.rx.counter, uint32(r.rxSets)
	if rate == 0 {
		rate = r.rate
	}
	reply.File = (&wav{channels: channelCount(r.rxMask), samples: r.rx, rate: rate}).bytes()
	return reply
}

// refusal returns a run's DEVICE_ERROR with res and its reason.
func refusal(res syscall.Errno, format string, args ...any) error {
	return control.Fail(api.Error_DEVICE_ERROR, res, "%s", fmt.Sprintf(format, args...))
}
