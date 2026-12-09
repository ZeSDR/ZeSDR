//
// duplex.go: the full-duplex pipeline that loopdelay drives (ARCH-142)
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

// A run sends one packet, packed once into its datagram at the run's
// start, again and again, played at once (counter 0), and sums the
// stream's reply to each played packet coherently, in complex128, one sum
// for each batch and receive channel (ARCH-142). Two stages:
//   - the sender, a goroutine of the run's own, sends the same bytes each
//     time and keeps packets in flight as far as the transmit ring's space
//     allows, as the last reply's header announces it (free_kb), each
//     packet taking its bytes less duplexRingLess, rounded up to a word,
//     and at most duplexInFlightMax;
//   - the receiver, on the caller's goroutine, reads each reply into one
//     buffer, matches it to the oldest packet in flight by its sample
//     counter (not before the run's start, not before the last reply's
//     end) and unpacks it straight into its batch's sums.
// A packet whose reply has not come within duplexReplyWait is lost; a
// reply of another counter, channels or sets is refused, not summed. The
// run ends when its packets are summed, at its time bound where it has
// one, or when its context is done: the sender stops, the replies in
// flight are drained for at most duplexDrainMax, and the receive set,
// transmit's switches and the chip's directions are put back as they were
// at the start.

package iq

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"sync"
	"syscall"
	"time"

	"zesdr-server/api"
	"zesdr-server/internal/control"
	"zesdr-server/internal/radio/chip"
	radionet "zesdr-server/internal/radio/net"
	"zesdr-server/internal/radio/port"
	"zesdr-server/internal/regs"
)

const (
	// duplexInFlightMax is the most packets in flight.
	duplexInFlightMax = 64
	// duplexReplyWait is how long a packet's reply is waited for.
	duplexReplyWait = 200 * time.Millisecond
	// duplexDrainMax is the longest drain of the replies in flight.
	duplexDrainMax = 200 * time.Millisecond
	// duplexRingLess and duplexRingWord are the bytes a packet takes less
	// of the ring, and the ring's word, in bytes.
	duplexRingLess, duplexRingWord = 4, 4
	// duplexUnbounded is the time bound of a run without one.
	duplexUnbounded = time.Duration(math.MaxInt64)
	// duplexKbSize is the bytes of free_kb's unit.
	duplexKbSize = 1024
)

// Duplex is the IQ stream's full-duplex pipeline on a port.
type Duplex struct {
	s *stream
}

// DuplexRun is what a run sends and sums.
type DuplexRun struct {
	// TxMask and RxMask are the transmit and receive channels, bit n
	// channel n + 1.
	TxMask, RxMask uint32
	// Tx is the packet's samples, set by set, the transmit channels' in
	// turn: its sets are len(Tx) over the transmit channels.
	Tx []complex64
	// Packets is the replies to sum; Batches the sums they are cut into,
	// 1 to Packets.
	Packets, Batches int
	// Duration is the run's upper bound in time; 0 for none.
	Duration time.Duration
	// Clip is the magnitude above which a summed reply's sample counts as
	// clipped, in a sample's units; 0 counts every sample but zeros.
	Clip float64
	// Batch, when given, is told at each batch's end the batches done, on
	// Run's goroutine.
	Batch func(done int)
}

// DuplexEnd is how a run ended.
type DuplexEnd int

const (
	// DuplexDone is a run whose packets were all summed.
	DuplexDone DuplexEnd = iota
	// DuplexTimeUp is a run whose time bound passed.
	DuplexTimeUp
	// DuplexCancelled is a run whose context was done.
	DuplexCancelled
)

// DuplexBatch is one batch's sum.
type DuplexBatch struct {
	// Count is the replies summed.
	Count int
	// Means is, for each receive channel, the sum over Count: one
	// reply's sets in a sample's units.
	Means [][]complex64
}

// DuplexResult is how far a run got.
type DuplexResult struct {
	// Batches are the batches reached, in order, the last one perhaps
	// short.
	Batches []DuplexBatch
	// Means is, for each receive channel, the sum of every reply summed
	// over Summed; nil for none.
	Means [][]complex64
	// First is, for each receive channel, the first reply summed, in a
	// sample's units; nil for none.
	First [][]complex64
	// Peaks is, for each receive channel, the largest magnitude of a
	// summed reply's sample; Clipped its samples above Clip.
	Peaks   []float64
	Clipped []int
	// Sent is the packets sent, Summed the replies summed, Refused the
	// replies refused, Drained the replies taken after the run's end, Lost
	// the packets sent whose reply was neither summed nor drained.
	Sent, Summed, Refused, Drained, Lost int
	// Elapsed is the time from the first packet to the run's end;
	// PerSecond the replies summed a second.
	Elapsed   time.Duration
	PerSecond float64
	// End is how the run ended.
	End DuplexEnd
}

// DuplexState is what a run switches, as it was: the receive set,
// transmit's switches and the chip's directions.
type DuplexState struct {
	kept kept
}

// kept is what a run switches, as it was at the run's start.
type kept struct {
	rxChannels, rxSets, duplex uint32
	txSource, txEnable, txAmp  uint32
	enabled                    port.Enable
}

// pipeline is one run's two stages and what they share.
type pipeline struct {
	// l is the run's socket; packet the run's datagram; reply the
	// receiver's buffer.
	l             *link
	packet, reply []byte
	// rxMask, rxN, sets, packets and batches are the run's words; cost a
	// packet's bytes in the ring.
	rxMask                            uint32
	rxN, sets, packets, batches, cost int
	// next is the least counter of the next reply.
	next uint64
	// sums holds per batch and channel the sum of its replies' sets;
	// counts the replies of each batch; first the first reply summed.
	sums   [][][]complex128
	counts []int
	first  [][]complex64
	// clip is the power above which a sample is clipped; peaks and
	// clipped per channel the largest power and the samples above clip.
	clip    int32
	peaks   []int32
	clipped []int
	// freeKb reads iq_tx_free_kb; batchDone is DuplexRun.Batch.
	freeKb    func() uint32
	batchDone func(done int)

	// mu guards what follows, cond tells of its changes.
	mu   sync.Mutex
	cond *sync.Cond
	// sent, summed, refused and drained are the run's counts.
	sent, summed, refused, drained int
	// flight holds the send times of the packets in flight, a ring of
	// duplexInFlightMax from head, count of them.
	flight      []time.Time
	head, count int
	// free is the transmit ring's space last announced, in bytes.
	free int
	// stop ends the sender; sendErr is its socket's error.
	stop    bool
	sendErr error
}

// NewDuplex returns the pipeline on p's IQ stream. Returns ENODEV on a
// build without the IQ stream (ARCH-131).
func NewDuplex(p *port.Port) (*Duplex, error) {
	if p.Blocks().Iq == nil {
		return nil, fmt.Errorf("the build has no IQ stream: %w", syscall.ENODEV)
	}
	return &Duplex{s: &stream{p: p, regs: p.Blocks().Iq}}, nil
}

// SetsMax returns the most sets a run's packet holds on txMask's channels,
// its reply on rxMask's, at the slots' payload now.
func (d *Duplex) SetsMax(txMask, rxMask uint32) int {
	payload := min(int(radionet.Payload(d.s.p.Blocks())), linkPayloadMax)
	return min(setsIn(payload, max(channelCount(txMask), channelCount(rxMask))), setsMax)
}

// Run runs r: needs init and slot 1 bound to Linux. The stream is put
// back as it was on every path. Returns how far the run got, and nil, the
// reply's error, CANCELLED when ctx was done (the result as far as it
// got), or the socket's.
func (d *Duplex) Run(ctx context.Context, r DuplexRun) (result DuplexResult, err error) {
	// The radio, slot 1 bound to Linux, the run's words.
	s := d.s
	if !s.p.Chip().Initialized() {
		return result, port.Failure(chip.ErrNotInitialized)
	}
	slotPort, bound := radionet.LinuxPort(s.p.Blocks(), regs.SlotIq)
	if !bound {
		return result, control.Fail(api.Error_FAILED_PRECONDITION, syscall.ENOTCONN,
			"slot %d is not bound for Linux: slot %d linux PORT first", regs.SlotIq, regs.SlotIq)
	}
	sets, err := r.check(d.SetsMax(r.TxMask, r.RxMask))
	if err != nil {
		return result, err
	}
	l, err := openLink(s.p, slotPort)
	if err != nil {
		return result, port.Failure(err)
	}
	defer l.close()

	// The run's datagram, packed once.
	p := newPipeline(l, r, sets, s.regs.TxFreeKb.Read)
	if p.packet, err = l.pack(make([]byte, api.IqHeaderSize+len(r.Tx)*api.IqSampleSize), 0, r.TxMask, r.Tx,
		sets); err != nil {
		return result, port.Failure(err)
	}

	// What the run switches, put back at its end on every path.
	k := s.keep()
	defer func() {
		err = errors.Join(err, s.putBack(k))
	}()

	// Settled, the counter before full duplex goes on, the ring's space;
	// then full duplex on the receive channels and the two stages.
	if _, err := s.settle(ctx, true, true, settleDefault); err != nil {
		return result, port.Failure(err)
	}
	p.next, p.free = s.counter(), int(s.regs.TxFreeKb.Read())*duplexKbSize
	if err := s.set(r.RxMask, uint32(sets), true); err != nil {
		return result, err
	}
	return p.run(ctx, r.Duration)
}

// check refuses a run's words out of range: channels, the packet's
// samples, sets beyond setsMost, packets, batches and the time bound.
// Returns the packet's sets.
func (r *DuplexRun) check(setsMost int) (int, error) {
	// The channels and the samples.
	txN, rxN := channelCount(r.TxMask), channelCount(r.RxMask)
	if txN == 0 || rxN == 0 || r.TxMask > channelsMax || r.RxMask > channelsMax {
		return 0, port.Invalid("channels %d and %d: 1 to %d each", r.TxMask, r.RxMask, channelsMax)
	}
	if len(r.Tx) == 0 || len(r.Tx)%txN != 0 || len(r.Tx)/txN > setsMost {
		return 0, port.Invalid("%d samples on %d channels: whole sets, 1 to %d", len(r.Tx), txN, setsMost)
	}

	// The packets, their batches and the time.
	if r.Packets < 1 || r.Batches < 1 || r.Batches > r.Packets {
		return 0, port.Invalid("%d packets in %d batches: 1 or more, 1 to the packets", r.Packets, r.Batches)
	}
	if r.Duration < 0 {
		return 0, port.Invalid("a time bound of %v: 0 (none) or more", r.Duration)
	}
	return len(r.Tx) / txN, nil
}

// keep returns what a run switches, as it is.
func (s *stream) keep() kept {
	rfic := &s.p.Blocks().Rfic
	return kept{rxChannels: s.regs.RxChannels.Read(), rxSets: s.regs.RxSets.Read(), duplex: s.regs.Duplex.Read(),
		txSource: rfic.TxSource.Read(), txEnable: s.regs.TxEnable.Read(), txAmp: rfic.TxAmp.Read(),
		enabled: s.p.Enabled()}
}

// putBack puts back what a run switched: the receive set, the packet under
// way waited out, then transmit's switches and the chip's directions.
// Returns SetEnable's error.
func (s *stream) putBack(k kept) error {
	// The receive set.
	sets := max(s.regs.RxSets.Read(), 1)
	s.set(k.rxChannels, max(k.rxSets, 1), k.duplex == on)
	s.waitPacket(sets)

	// Transmit's switches, then the chip's directions, also after a cancel.
	rfic := &s.p.Blocks().Rfic
	rfic.TxAmp.Write(k.txAmp)
	s.regs.TxEnable.Write(k.txEnable)
	rfic.TxSource.Write(k.txSource)
	return s.p.SetEnable(context.Background(), k.enabled)
}

// newPipeline returns the stages of r on l, packets of sets sets, freeKb
// reading iq_tx_free_kb.
func newPipeline(l *link, r DuplexRun, sets int, freeKb func() uint32) *pipeline {
	// The words, and the cost of the datagram in the ring.
	rxN := channelCount(r.RxMask)
	bytes := api.IqHeaderSize + len(r.Tx)*api.IqSampleSize
	p := &pipeline{l: l, reply: make([]byte, linkPayloadMax), rxMask: r.RxMask, rxN: rxN, sets: sets,
		packets: r.Packets, batches: r.Batches, freeKb: freeKb, batchDone: r.Batch, flight: make([]time.Time, duplexInFlightMax),
		cost:   (bytes - duplexRingLess + duplexRingWord - 1) / duplexRingWord * duplexRingWord,
		counts: make([]int, r.Batches), sums: make([][][]complex128, r.Batches),
		clip: int32(min(r.Clip*r.Clip, math.MaxInt32)), peaks: make([]int32, rxN), clipped: make([]int, rxN)}
	p.cond = sync.NewCond(&p.mu)

	// Each batch's sums.
	for b := range p.sums {
		p.sums[b] = make([][]complex128, rxN)
		for c := range p.sums[b] {
			p.sums[b][c] = make([]complex128, sets)
		}
	}
	return p
}

// run runs the sender and the receiver until the packets are summed, the
// time bound passes (none for 0) or ctx is done, then stops the sender and
// drains the replies in flight. Returns the result, and nil, CANCELLED
// when ctx was done, or the socket's error.
func (p *pipeline) run(ctx context.Context, bound time.Duration) (DuplexResult, error) {
	// The sender, then replies until the run ends.
	began := time.Now()
	deadline := began.Add(duplexUnbounded)
	if bound > 0 {
		deadline = began.Add(bound)
	}
	var wg sync.WaitGroup
	wg.Go(p.sender)
	end, err := DuplexDone, error(nil)
	for p.going() {
		if ctx.Err() != nil {
			end, err = DuplexCancelled, port.Failure(ctx.Err())
			break
		}
		if !time.Now().Before(deadline) {
			end = DuplexTimeUp
			break
		}
		if err = p.receiveOne(deadline, true); err != nil {
			break
		}
	}
	elapsed := time.Since(began)

	// The sender stopped, the replies in flight drained.
	p.halt()
	wg.Wait()
	p.drain()
	if err == nil && p.sendErr != nil {
		err = port.Failure(p.sendErr)
	}
	return p.result(end, elapsed), err
}

// sender sends the run's packet while the run lasts.
func (p *pipeline) sender() {
	for p.sendOne() {
	}
}

// sendOne waits until a packet may go, takes its place in flight and sends
// the run's datagram. Returns false once the run stops or a send fails.
func (p *pipeline) sendOne() bool {
	// A place in flight, the ring's space and the packets left allowing.
	p.mu.Lock()
	for !p.stop && !p.mayPass() {
		p.cond.Wait()
	}
	if p.stop {
		p.mu.Unlock()
		return false
	}
	p.flight[(p.head+p.count)%len(p.flight)] = time.Now()
	p.count++
	p.sent++
	p.mu.Unlock()

	// The same bytes; a socket's error stops the run.
	if _, err := p.l.conn.Write(p.packet); err != nil {
		p.mu.Lock()
		p.sendErr, p.stop = err, true
		p.cond.Broadcast()
		p.mu.Unlock()
		return false
	}
	return true
}

// mayPass says whether one more packet may go: the summed and in flight
// below the run's packets, those in flight below the ring's space in
// packets and duplexInFlightMax; mu is held. A conservative bound: every
// packet in flight counts against the space announced, which already
// excludes those of them in the ring.
func (p *pipeline) mayPass() bool {
	return p.summed+p.count < p.packets && p.count < min(duplexInFlightMax, p.free/p.cost)
}

// going says whether the run goes on: replies left to sum and the sender
// without an error.
func (p *pipeline) going() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.summed < p.packets && p.sendErr == nil
}

// halt stops the sender.
func (p *pipeline) halt() {
	p.mu.Lock()
	p.stop = true
	p.cond.Broadcast()
	p.mu.Unlock()
}

// receiveOne reads one datagram until a slice's end or deadline, takes it
// (summed when sum is set, else drained) and lets go of the packets in
// flight past duplexReplyWait. Returns nil, or the socket's error.
func (p *pipeline) receiveOne(deadline time.Time, sum bool) error {
	// A read of one slice at most.
	wait := time.Now().Add(readSlice)
	if deadline.Before(wait) {
		wait = deadline
	}
	p.l.conn.SetReadDeadline(wait)
	n, err := p.l.conn.Read(p.reply)
	if err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
		return err
	}

	// The datagram taken, then the packets whose reply is overdue.
	if err == nil {
		p.take(p.reply[:n], sum)
	}
	p.expire(time.Now())
	return nil
}

// take takes a datagram: a sample packet's free_kb, header-only too; a
// reply of the run's channels, sets and a counter not before next, while a
// packet is in flight, matched to the oldest and summed into its batch
// (sum) or drained, a batch's end told to Batch; such a reply with none in
// flight, one whose packet was let go, taken as no more than its packet's
// loss; any other reply refused.
func (p *pipeline) take(d []byte, sum bool) {
	// A sample packet's header, its announced space.
	if len(d) < api.IqHeaderSize || api.IqGetType(d) != api.PacketTypeIqSamples {
		return
	}
	sets, counter := int(api.IqGetSets(d)), api.IqGetCounter(d)
	whole := uint32(api.IqGetChannels(d)) == p.rxMask && sets == p.sets &&
		len(d) == api.IqHeaderSize+sets*p.rxN*api.IqSampleSize && counter >= p.next

	// The reply matched to the oldest packet in flight, or refused.
	p.mu.Lock()
	p.free = int(api.IqGetFreeKb(d)) * duplexKbSize
	matched := sets != 0 && whole && p.count > 0
	batch, ends, first := p.summed*p.batches/p.packets, false, false
	switch {
	case matched && sum:
		p.summed++
		ends = p.summed == p.packets || p.summed*p.batches/p.packets != batch
		first = p.summed == 1
	case matched:
		p.drained++
	case sets != 0 && !whole:
		p.refused++
	}
	if matched {
		p.head, p.count = (p.head+1)%len(p.flight), p.count-1
	}
	p.cond.Broadcast()
	p.mu.Unlock()
	if !matched {
		return
	}

	// Its samples added into the batch's sums, a batch's end told.
	p.next = counter + uint64(sets)
	if !sum {
		return
	}
	p.add(d[api.IqHeaderSize:], batch, first)
	if ends && p.batchDone != nil {
		p.batchDone(batch + 1)
	}
}

// add adds a reply's samples, set by set and channel by channel, into
// batch's sums, each sample's power into its channel's peak and its
// clipped count; the run's first reply (first) kept as it came.
func (p *pipeline) add(samples []byte, batch int, first bool) {
	sums := p.sums[batch]
	if first {
		p.first = make([][]complex64, p.rxN)
		for c := range p.first {
			p.first[c] = make([]complex64, p.sets)
		}
	}
	for set := range p.sets {
		for c := range p.rxN {
			re, im := api.IqSampleUnpack(samples)
			sums[c][set] += complex(float64(re), float64(im))
			if first {
				p.first[c][set] = complex(float32(re), float32(im))
			}
			power := int32(re)*int32(re) + int32(im)*int32(im)
			p.peaks[c] = max(p.peaks[c], power)
			if power > p.clip {
				p.clipped[c]++
			}
			samples = samples[api.IqSampleSize:]
		}
	}
	p.counts[batch]++
}

// expire lets go of the packets in flight sent duplexReplyWait before now
// and more; with none in flight, the ring's space is read anew.
func (p *pipeline) expire(now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for p.count > 0 && now.Sub(p.flight[p.head]) > duplexReplyWait {
		p.head, p.count = (p.head+1)%len(p.flight), p.count-1
	}
	if p.count == 0 {
		p.free = int(p.freeKb()) * duplexKbSize
	}
	p.cond.Broadcast()
}

// drain takes the replies of the packets in flight, for duplexDrainMax at
// most, summing none.
func (p *pipeline) drain() {
	deadline := time.Now().Add(duplexDrainMax)
	for time.Now().Before(deadline) && p.inFlight() > 0 {
		if p.receiveOne(deadline, false) != nil {
			return
		}
	}
}

// inFlight returns the packets in flight.
func (p *pipeline) inFlight() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.count
}

// result returns the run's result: each batch reached, its sums over its
// count; the counts; the time and the rate.
func (p *pipeline) result(end DuplexEnd, elapsed time.Duration) DuplexResult {
	// The counts.
	r := DuplexResult{Sent: p.sent, Summed: p.summed, Refused: p.refused, Drained: p.drained,
		Lost: p.sent - p.summed - p.drained, Elapsed: elapsed, End: end}
	if elapsed > 0 {
		r.PerSecond = float64(p.summed) / elapsed.Seconds()
	}

	// Each channel's peak and clipped samples.
	for c, power := range p.peaks {
		r.Peaks = append(r.Peaks, math.Sqrt(float64(power)))
		r.Clipped = append(r.Clipped, p.clipped[c])
	}

	// Each batch reached, its means, and the means of all.
	all := make([][]complex128, p.rxN)
	for c := range all {
		all[c] = make([]complex128, p.sets)
	}
	for b, count := range p.counts {
		if count == 0 {
			continue
		}
		r.Batches = append(r.Batches, DuplexBatch{Count: count, Means: means(p.sums[b], count)})
		for c, sum := range p.sums[b] {
			for i, z := range sum {
				all[c][i] += z
			}
		}
	}
	if p.summed > 0 {
		r.Means, r.First = means(all, p.summed), p.first
	}
	return r
}

// means returns each channel's sums over count, as complex64.
func means(sums [][]complex128, count int) [][]complex64 {
	out := make([][]complex64, len(sums))
	for c, sum := range sums {
		out[c] = make([]complex64, len(sum))
		for i, z := range sum {
			out[c][i] = complex64(z / complex(float64(count), 0))
		}
	}
	return out
}

// State returns what a run switches, as it is, for Restore.
func (d *Duplex) State() DuplexState {
	return DuplexState{kept: d.s.keep()}
}

// Restore puts back what a run switches as State found it: the receive
// set, transmit's switches and the chip's directions. Returns SetEnable's
// error.
func (d *Duplex) Restore(state DuplexState) error {
	return d.s.putBack(state.kept)
}
