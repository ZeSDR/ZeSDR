//
// stream.go: the IQ stream's settings, its counts and the sample counter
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

// The receive channels, the sets a packet holds and full duplex are one
// set, committed by iq_apply (REG-003); transmit is four switches that go
// on and off together: the stream as the transmit port's source, its
// playing, the amplifier and the chip's transmit. Before a run counts
// anything, what it switched on settles (REQ-RAD-008).

package iq

import (
	"context"
	"errors"
	"time"

	"zesdr-server/api"
	"zesdr-server/internal/radio/chip"
	radionet "zesdr-server/internal/radio/net"
	"zesdr-server/internal/radio/port"
	"zesdr-server/internal/regs"
)

const (
	// channelsMax is the receive channels' mask with both channels.
	channelsMax = 1<<api.IqChannelsMax - 1
	// setsMax is the most sample sets a packet holds.
	setsMax = 1<<api.IqSetsBits - 1
	// idleMaxMs is the longest wait before a header-only packet.
	idleMaxMs = 2000
	// applyCommit is iq_apply's bit: the set written is the set.
	applyCommit = 1
	// on and off are the stream's switches' values.
	on, off = 1, 0
	// halfWord is the bits of a register's word, for the counter's carry.
	halfWord = 32
	// rateMin is the lowest sample rate: ARCH-029's slowest data clock in
	// 2R2T, two words a set; a packet's time is reckoned at it when the
	// driver gives none.
	rateMin = port.RateSlowestHz / 2
	// packetSlack is a wait beyond a packet's time: the commit's way to the
	// port's clock and the packet's last words to the slot.
	packetSlack = time.Millisecond
	// rxFirstSample is the wait between the chip's receive switched on
	// and the stream's start, so that a run's first sample is the chip's,
	// not one of the sets of zeros that come before it.
	rxFirstSample = time.Millisecond
)

// stream is the IQ stream on the port's blocks.
type stream struct {
	p    *port.Port
	regs *regs.Iq
}

// counter reads the 64-bit sample counter, rfic_time: read again until
// no carry passes between its two words.
func (s *stream) counter() uint64 {
	t := &s.p.Blocks().Rfic.Time
	now := t.Read()
	for {
		before := now
		now = t.Read()
		if now>>halfWord == before>>halfWord {
			return now
		}
	}
}

// state reads the stream's settings and counts, and the port's source and
// directions.
func (s *stream) state() *api.StreamReply {
	r := s.regs
	rfic := &s.p.Blocks().Rfic
	return &api.StreamReply{
		RxChannels: r.RxChannels.Read(), RxSets: r.RxSets.Read(), IdleMs: r.IdleMs.Read(),
		TxEnable: r.TxEnable.Read(), TxFreeKb: r.TxFreeKb.Read(), TxFault: r.TxFault.Read(),
		Counter: s.counter(), RxPackets: r.RxPackets.Read(), RxHeld: r.RxHeld.Read(),
		RxDropped: r.RxDropped.Read(), TxPackets: r.TxPackets.Read(), TxUnknown: r.TxUnknown.Read(),
		TxLate: r.TxLate.Read(), TxOverflow: r.TxOverflow.Read(), TxFlushed: r.TxFlushed.Read(),
		TxDisabled: r.TxDisabled.Read(), TxSource: rfic.TxSource.Read(), Enable: rfic.Enable.Read(),
		Duplex: r.Duplex.Read(),
	}
}

// set writes the receive set, the channels (0 to channelsMax), the sets a
// packet holds (1 to setsMax) and full duplex, and commits it. Returns an
// argument's error, nothing written.
func (s *stream) set(channels, sets uint32, duplex bool) error {
	if channels > channelsMax || sets < 1 || sets > setsMax {
		return port.Invalid("channels %d, %d sets: channels 0 to %d, 1 to %d sets", channels, sets, channelsMax, setsMax)
	}
	d := uint32(off)
	if duplex {
		d = on
	}
	s.regs.RxChannels.Write(channels)
	s.regs.RxSets.Write(sets)
	s.regs.Duplex.Write(d)
	s.regs.Apply.Write(applyCommit)
	return nil
}

// setRx sets the receive channels and, when sets is not 0, the sets a
// packet holds, a packet within a slot's payload; the chip's receive goes
// on with channels, before the stream starts, so that a run's first
// sample is the chip's, and off without, once the packet under way has
// ended, so that none is cut.
func (s *stream) setRx(ctx context.Context, channels, sets uint32) error {
	// The set, its packet within a slot's payload: the slot sends no
	// larger one.
	before, beforeSets := s.regs.RxChannels.Read(), max(s.regs.RxSets.Read(), 1)
	if sets == 0 {
		sets = beforeSets
	}
	if n := channelCount(channels); n != 0 {
		if fits := setsIn(int(radionet.Payload(s.p.Blocks())), n); int(sets) > fits {
			return port.Invalid("%d sets of %d channels: a packet holds %d at the SDR's MTU", sets, n, fits)
		}
	}

	// The chip's receive on first, where it is off, and its first samples
	// waited for: the stream then starts with the chip's sample.
	e := s.p.Enabled()
	if channels != 0 && e&port.EnableRx == 0 {
		if err := s.p.SetEnable(ctx, e|port.EnableRx); err != nil {
			return err
		}
		time.Sleep(rxFirstSample)
	}

	// The set, the packet under way waited out when the stream stops.
	if err := s.set(channels, sets, s.regs.Duplex.Read() == on); err != nil {
		return err
	}
	if channels != 0 {
		return nil
	}
	if before != 0 {
		s.waitPacket(beforeSets)
	}

	// The chip's receive off with the stream.
	return s.p.SetEnable(ctx, s.p.Enabled()&^port.EnableRx)
}

// waitPacket waits a packet's time of sets sets at the sample rate, and
// packetSlack: the packet under way when the stream stopped has ended.
func (s *stream) waitPacket(sets uint32) {
	rate, err := s.p.Chip().SampleRate(chip.RX)
	if err != nil || rate == 0 {
		rate = rateMin
	}
	time.Sleep(time.Duration(sets)*time.Second/time.Duration(rate) + packetSlack)
}

// setDuplex switches full duplex, the receive set as it is otherwise.
func (s *stream) setDuplex(duplex bool) {
	s.set(s.regs.RxChannels.Read(), max(s.regs.RxSets.Read(), 1), duplex)
}

// setIdle sets the wait before a header-only packet, 0 (never) to
// idleMaxMs.
func (s *stream) setIdle(ms uint32) error {
	if ms > idleMaxMs {
		return port.Invalid("an idle time of %d ms: 0 to %d", ms, idleMaxMs)
	}
	s.regs.IdleMs.Write(ms)
	return nil
}

// setTx switches transmit's four switches on or off together; transmit on
// that the chip refuses (its synthesizer without a lock) leaves all four
// off. Returns SetEnable's error.
func (s *stream) setTx(ctx context.Context, txOn bool) error {
	rfic := &s.p.Blocks().Rfic

	// On: the source, the playing, the amplifier, then the chip.
	if txOn {
		rfic.TxSource.Write(regs.RficTxStream)
		s.regs.TxEnable.Write(on)
		rfic.TxAmp.Write(on)
		err := s.p.SetEnable(ctx, s.p.Enabled()|port.EnableTx)
		if err == nil {
			return nil
		}
		return errors.Join(err, s.txOff())
	}

	// Off: the chip, then the rest.
	return errors.Join(s.p.SetEnable(ctx, s.p.Enabled()&^port.EnableTx), s.txOff())
}

// txOff switches the amplifier, the playing and the stream's source off,
// the chip's transmit as it is. Returns nil.
func (s *stream) txOff() error {
	rfic := &s.p.Blocks().Rfic
	rfic.TxAmp.Write(off)
	s.regs.TxEnable.Write(off)
	rfic.TxSource.Write(regs.RficTxZeros)
	return nil
}

// quiet stops the stream: no playing, the port's source and amplifier
// off; no receive channel and no duplex, committed, and the packet under
// way waited out, so that the lease's end cuts none.
func (s *stream) quiet() {
	s.txOff()
	before, sets := s.regs.RxChannels.Read(), max(s.regs.RxSets.Read(), 1)
	s.set(0, sets, false)
	if before != 0 {
		s.waitPacket(sets)
	}
}

// settle switches on what a run needs, receive (rx) and transmit (tx), and
// waits until wait has passed since the radio's last change. Returns the
// time waited, or a switch's error.
func (s *stream) settle(ctx context.Context, rx, tx bool, wait time.Duration) (time.Duration, error) {
	// What is switched on settles from now.
	e := s.p.Enabled()
	if tx && !(s.regs.TxEnable.Read() == on && e&port.EnableTx != 0) {
		if err := s.setTx(ctx, true); err != nil {
			return 0, err
		}
	}
	if rx && e&port.EnableRx == 0 {
		if err := s.p.SetEnable(ctx, s.p.Enabled()|port.EnableRx); err != nil {
			return 0, err
		}
	}

	// The rest of the time since the last change.
	left := max(wait-time.Since(s.p.Changed()), 0)
	select {
	case <-time.After(left):
		return left, nil
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}
