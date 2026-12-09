//
// loopdelay.go: the delay from TX to RX through the data port (ARCH-142)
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

// loopdelay checks its words, the configurations' rates against the
// build's limits and slot 1 before it changes anything, keeps the chip's
// mode and settings and the stream's switches, and gives them back on
// every path, after an error or a cancel too, the chip's test generator
// off; at a lease's end or the server's stop, which power the chip down,
// the stream's switches alone. For each carrier and
// each of loopdelayConfigs, a test: init in the configuration's mode, the
// data port tuned, the rate, the RF bandwidths, the LOs, the gains and the
// chip's digital loopback set and read back; the pulse sent and its
// replies summed by iq's Duplex; the delay and the fit's figures of the
// sum of all, the standard error and the spread of the batches' delays,
// the batches fitted after the run on every core; with data, each
// channel's finished data too: each batch's delay and phase, the first
// reply, the mean and the mean's correlation; a Progress as each batch
// ends, and a Progress.loopdelay as each test ends (ARCH-142). A run that
// measured no reply is answered DEVICE_ERROR, ENODATA.

package selftest

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync"
	"syscall"
	"time"

	"zesdr-server/api"
	"zesdr-server/internal/control"
	"zesdr-server/internal/radio/chip"
	"zesdr-server/internal/radio/iq"
	radionet "zesdr-server/internal/radio/net"
	"zesdr-server/internal/radio/port"
	"zesdr-server/internal/radio/rxtx"
	"zesdr-server/internal/regs"
)

const (
	// loopdelayPacketsDefault and loopdelayPacketsMax are a test's
	// replies by default and at most.
	loopdelayPacketsDefault, loopdelayPacketsMax = 10_000, 1_000_000
	// loopdelayDurationMax is a test's longest measuring time at most, in
	// ms; 0 is none, the default (ARCH-142).
	loopdelayDurationMax = 60_000
	// loopdelayStepDefault and loopdelayStepMin are the sweep's step by
	// default and at least, in Hz.
	loopdelayStepDefault, loopdelayStepMin = 100_000_000, 1_000_000
	// loopdelayBatchesDefault and loopdelayBatchesMax are the batches a
	// test's replies are summed in by default and at most.
	loopdelayBatchesDefault, loopdelayBatchesMax = 20, 10_000
	// loopdelayBandwidth is the RF bandwidths, a share of the rate.
	loopdelayBandwidth = 0.6
	// loopdelayClipLevel is a clipped sample's magnitude, a share of full
	// scale; loopdelayClipShare the share of clipped samples that is
	// clipping.
	loopdelayClipLevel, loopdelayClipShare = 0.9, 0.001
	// loopdelayNsPerS is a second in ns.
	loopdelayNsPerS = 1e9
	// loopdelayRateFast and loopdelayRateSlow are the sample rates of
	// 1R1T and 2R2T.
	loopdelayRateFast, loopdelayRateSlow = 61_440_000, 30_720_000
	// loopdelayInternal and loopdelayExternal are the paths' names.
	loopdelayInternal, loopdelayExternal = "internal", "external"
	// loopdelayDone and loopdelayTime are how a test ended.
	loopdelayDone, loopdelayTime = "done", "time"
)

// loopdelayConfig is one configuration of the tests: its name, init's
// mode and channels, the sample rate and the stream's channels.
type loopdelayConfig struct {
	name           string
	mode           api.Mode
	rx, tx         uint32
	rate           uint32
	txMask, rxMask uint32
}

// loopdelayConfigs are the tests at a carrier, in their order.
var loopdelayConfigs = []loopdelayConfig{
	{"TX1->RX1 1R1T", api.Mode_MODE_1R1T, 1, 1, loopdelayRateFast, 1, 1},
	{"TX2->RX2 1R1T", api.Mode_MODE_1R1T, 2, 2, loopdelayRateFast, 2, 2},
	{"TX1+TX2->RX1+RX2 2R2T", api.Mode_MODE_2R2T, 0, 0, loopdelayRateSlow, 3, 3},
}

// loopdelayPlan is a run's words, checked, with their defaults.
type loopdelayPlan struct {
	rxGain, txGain    int32
	first, last, step uint64
	internal          bool
	durationMs        uint32
	packets, batches  int
	carriers, tests   int
	path              string
	duration          time.Duration
	one, data         bool
}

// radioStep is one setting of a direction, as rx and tx take it.
type radioStep struct {
	d   chip.Direction
	req *api.RadioSetRequest
}

// radioKept is what a run changes, as it found it: the driver's mode and
// settings, and the stream's switches.
type radioKept struct {
	initialized      bool
	mode             api.Mode
	rx, tx           uint32
	rate, rxBw, txBw uint64
	rxLO, txLO       uint64
	rxGains, txGains []int32
	stream           iq.DuplexState
}

// loopdelay runs req's tests on p through d, telling progress each batch
// of a test as it ends, its fraction the tests done, and each test with
// its figures as it ends. Returns the reply, or its error: INVALID_ARGUMENT
// for a word out of range, FAILED_PRECONDITION without slot 1 for Linux,
// CANCELLED once ctx is done, DEVICE_ERROR with ENODATA when no reply
// was measured, or a step's.
func loopdelay(ctx context.Context, progress func(*api.Progress), p *port.Port, d *iq.Duplex,
	req *api.LoopdelayRequest) (reply *api.LoopdelayReply, err error) {
	// The words, the configurations' rates within the build's limits, and
	// slot 1, before anything changes.
	plan, err := planOf(req)
	if err != nil {
		return nil, err
	}
	for _, c := range loopdelayConfigs {
		if err := p.CheckRate(c.rate, c.mode); err != nil {
			return nil, err
		}
	}
	if _, bound := radionet.LinuxPort(p.Blocks(), regs.SlotIq); !bound {
		return nil, control.Fail(api.Error_FAILED_PRECONDITION, syscall.ENOTCONN,
			"slot %d is not bound for Linux: slot %d linux PORT first", regs.SlotIq, regs.SlotIq)
	}

	// What the run changes, given back on every path; the chip's part not
	// at a lease's end or the server's stop, which power it down.
	k, err := keepRadio(p, d)
	if err != nil {
		return nil, port.Failure(err)
	}
	defer func() {
		if back := giveBack(context.WithoutCancel(ctx), p, d, k, !control.Ending(ctx)); back != nil {
			reply, err = nil, errors.Join(err, port.Failure(back))
		}
	}()

	// Each carrier, each configuration at it.
	reply = &api.LoopdelayReply{Part: rxtx.Device, FirstHz: plan.first, LastHz: plan.last, DurationMs: plan.durationMs,
		Path: plan.path, PacketsPerTest: uint32(plan.packets)}
	if !plan.one {
		reply.StepHz = plan.step
	}
	measured := 0
	for n := range plan.carriers {
		hz := plan.first + uint64(n)*plan.step
		for _, c := range loopdelayConfigs {
			// The test, cancelled between tests too.
			if ctx.Err() != nil {
				return nil, port.Failure(ctx.Err())
			}
			done := float32(reply.Tests)
			batch := func(batches int) {
				fraction := (done + float32(batches)/float32(plan.batches)) / float32(plan.tests)
				progress(&api.Progress{Phase: fmt.Sprintf("loopdelay %d Hz, %s: batch %d of %d", hz, c.name,
					batches, plan.batches), Fraction: &fraction})
			}
			test, err := runTest(ctx, p, d, c, hz, plan, batch)
			if err != nil {
				return nil, err
			}

			// Its counts into the reply, and its progress.
			reply.Results = append(reply.Results, test)
			reply.Tests++
			reply.Packets += test.Packets
			reply.Summed += test.Summed
			for _, ch := range test.Channels {
				measured += int(ch.Measured)
			}
			fraction := float32(reply.Tests) / float32(plan.tests)
			progress(&api.Progress{Phase: fmt.Sprintf("loopdelay %d Hz, %s", hz, c.name), Fraction: &fraction,
				Detail: &api.Progress_Loopdelay{Loopdelay: test}})
		}
		reply.Frequencies++
	}

	// A run that measured nothing.
	if measured == 0 {
		return nil, control.Fail(api.Error_DEVICE_ERROR, syscall.ENODATA, "no test measured a reply")
	}
	return reply, nil
}

// planOf checks req's words and fills in their defaults. Returns the
// plan, or INVALID_ARGUMENT naming the word.
func planOf(req *api.LoopdelayRequest) (loopdelayPlan, error) {
	// The gains, as rx and tx take them.
	plan := loopdelayPlan{rxGain: req.GetRxGainMdb(), txGain: req.GetTxGainMdb(), internal: req.GetInternal(),
		path: loopdelayExternal, durationMs: req.GetDurationMs(), packets: int(req.GetPackets()),
		batches: int(req.GetBatches()), data: req.GetData()}
	for _, g := range []struct {
		name string
		d    chip.Direction
		mdb  int32
	}{{"rx_gain_mdb", chip.RX, plan.rxGain}, {"tx_gain_mdb", chip.TX, plan.txGain}} {
		if rxtx.Check(g.d, gainRequest(g.mdb, nil)) != nil {
			return plan, port.Invalid("%s %d: out of its range", g.name, g.mdb)
		}
	}
	if plan.internal {
		plan.path = loopdelayInternal
	}

	// The carriers: one, or a sweep of the AD9361's range in steps.
	hz, step := req.GetHz(), req.GetStepHz()
	switch {
	case hz != 0 && step != 0:
		return plan, port.Invalid("step_hz %d with hz: a sweep's alone", step)
	case hz != 0 && (hz < chip.MinLOHz || hz > chip.MaxLOHz):
		return plan, port.Invalid("hz %d: %d to %d", hz, uint64(chip.MinLOHz), uint64(chip.MaxLOHz))
	case hz == 0 && step != 0 && (step < loopdelayStepMin || step > chip.MaxLOHz):
		return plan, port.Invalid("step_hz %d: %d to %d", step, loopdelayStepMin, uint64(chip.MaxLOHz))
	}
	plan.first, plan.last, plan.step, plan.one = hz, hz, step, hz != 0
	if step == 0 {
		plan.step = loopdelayStepDefault
	}
	if !plan.one {
		plan.first, plan.last = chip.MinLOHz, chip.MaxLOHz
	}
	plan.carriers = int((plan.last-plan.first)/plan.step) + 1
	plan.last = plan.first + uint64(plan.carriers-1)*plan.step
	plan.tests = plan.carriers * len(loopdelayConfigs)

	// The time, the packets and their batches.
	switch {
	case plan.durationMs > loopdelayDurationMax:
		return plan, port.Invalid("duration_ms %d: 1 to %d, 0 for none", plan.durationMs, loopdelayDurationMax)
	case plan.packets > loopdelayPacketsMax:
		return plan, port.Invalid("packets %d: 1 to %d", plan.packets, loopdelayPacketsMax)
	}
	if plan.packets == 0 {
		plan.packets = loopdelayPacketsDefault
	}
	switch {
	case plan.batches == 0:
		plan.batches = min(loopdelayBatchesDefault, plan.packets)
	case plan.batches > min(loopdelayBatchesMax, plan.packets):
		return plan, port.Invalid("batches %d: 1 to %d and to the packets, %d", plan.batches,
			loopdelayBatchesMax, plan.packets)
	}
	plan.duration = time.Duration(plan.durationMs) * time.Millisecond
	return plan, nil
}

// gainRequest returns the setting of a gain of mdb, on channel when one
// is named.
func gainRequest(mdb int32, channel *uint32) *api.RadioSetRequest {
	return &api.RadioSetRequest{Setting: api.Setting_SETTING_GAIN, Value: &api.RadioSetRequest_GainMdb{GainMdb: mdb},
		Channel: channel}
}

// hzRequest returns the setting of a frequency of hz.
func hzRequest(setting api.Setting, hz uint64) *api.RadioSetRequest {
	return &api.RadioSetRequest{Setting: setting, Value: &api.RadioSetRequest_Hz{Hz: hz}}
}

// keepRadio returns what a run changes, as it is: the driver's mode and
// settings where it is up, the stream's switches. Returns a reading's
// error.
func keepRadio(p *port.Port, d *iq.Duplex) (radioKept, error) {
	// The stream's switches, the driver's state.
	k := radioKept{stream: d.State(), initialized: p.Chip().Initialized()}
	k.mode, k.rx, k.tx = p.Mode()
	if !k.initialized {
		return k, nil
	}

	// Its settings, each read as rx and tx read them.
	for _, s := range []struct {
		d       chip.Direction
		setting api.Setting
		hz      *uint64
		gains   *[]int32
	}{
		{chip.RX, api.Setting_SETTING_RATE, &k.rate, nil},
		{chip.RX, api.Setting_SETTING_BANDWIDTH, &k.rxBw, nil},
		{chip.TX, api.Setting_SETTING_BANDWIDTH, &k.txBw, nil},
		{chip.RX, api.Setting_SETTING_LO, &k.rxLO, nil},
		{chip.TX, api.Setting_SETTING_LO, &k.txLO, nil},
		{chip.RX, api.Setting_SETTING_GAIN, nil, &k.rxGains},
		{chip.TX, api.Setting_SETTING_GAIN, nil, &k.txGains},
	} {
		r, err := rxtx.Get(p, s.d, s.setting)
		if err != nil {
			return k, err
		}
		if s.hz != nil {
			*s.hz = hzOf(r)
		} else {
			*s.gains = r.GetGainMdb()
		}
	}
	return k, nil
}

// hzOf returns a reading's frequency: its LO, rate or bandwidth, the one
// it holds.
func hzOf(r *api.RadioReply) uint64 {
	switch {
	case r.LoHz != nil:
		return r.GetLoHz()
	case r.RateHz != nil:
		return r.GetRateHz()
	}
	return r.GetBandwidthHz()
}

// giveBack puts back what keepRadio kept: with withChip, the driver in
// its mode, the data port tuned, its settings, and its test generator off
// (its digital loopback and a tone, ARCH-142), or, where it was not up,
// the chip reset; then the stream's switches and the chip's directions.
// Returns the first error.
func giveBack(ctx context.Context, p *port.Port, d *iq.Duplex, k radioKept, withChip bool) error {
	// The driver as it was.
	var err error
	switch {
	case !withChip:
	case k.initialized:
		err = initTuned(ctx, p, k.mode, k.rx, k.tx)
		if err == nil {
			err = setRadio(ctx, p, k.mode, k.rate, k.rxBw, k.txBw, k.rxLO, k.txLO, k.rxGains, k.txGains)
		}
		if err == nil {
			err = p.Chip().Loopback(false)
		}
	case p.Chip().Initialized():
		err = p.Reset(ctx)
	}

	// The stream's switches and the chip's directions.
	return errors.Join(err, d.Restore(k.stream))
}

// initTuned sets the chip up in mode on channels rx and tx and tunes the
// data port. Returns Init's or Tune's error.
func initTuned(ctx context.Context, p *port.Port, mode api.Mode, rx, tx uint32) error {
	if err := p.Init(ctx, mode, rx, tx); err != nil {
		return err
	}
	_, err := p.Tune(ctx, 0)
	return err
}

// setRadio sets the rate, the bandwidths, the LOs and the gains, in that
// order, as rx and tx set them; a gain on each channel of mode from
// gains, the one channel's first in 1R1T. Returns the first error.
func setRadio(ctx context.Context, p *port.Port, mode api.Mode, rate, rxBw, txBw, rxLO, txLO uint64,
	rxGains, txGains []int32) error {
	// The frequencies.
	steps := []radioStep{
		{chip.RX, hzRequest(api.Setting_SETTING_RATE, rate)},
		{chip.RX, hzRequest(api.Setting_SETTING_BANDWIDTH, rxBw)},
		{chip.TX, hzRequest(api.Setting_SETTING_BANDWIDTH, txBw)},
		{chip.RX, hzRequest(api.Setting_SETTING_LO, rxLO)},
		{chip.TX, hzRequest(api.Setting_SETTING_LO, txLO)},
	}

	// The gains, a channel each in 2R2T, the one channel's in 1R1T.
	for _, g := range []struct {
		d     chip.Direction
		gains []int32
	}{{chip.RX, rxGains}, {chip.TX, txGains}} {
		if mode != api.Mode_MODE_2R2T {
			steps = append(steps, radioStep{g.d, gainRequest(g.gains[0], nil)})
			continue
		}
		for ch := range g.gains {
			channel := uint32(ch + 1)
			steps = append(steps, radioStep{g.d, gainRequest(g.gains[ch], &channel)})
		}
	}

	// Each set in its order.
	for _, s := range steps {
		if _, err := rxtx.Set(ctx, p, s.d, s.req); err != nil {
			return err
		}
	}
	return nil
}

// runTest runs configuration c at carrier hz, batch told each batch's
// end. Returns the test's figures, or a step's error.
func runTest(ctx context.Context, p *port.Port, d *iq.Duplex, c loopdelayConfig, hz uint64,
	plan loopdelayPlan, batch func(done int)) (*api.LoopdelayTest, error) {
	// Set up: init, tuned, the settings and the path, read back.
	bandwidth := uint64(loopdelayBandwidth * float64(c.rate))
	if err := initTuned(ctx, p, c.mode, c.rx, c.tx); err != nil {
		return nil, port.Failure(err)
	}
	gains := func(mdb int32) []int32 { return []int32{mdb, mdb} }
	if err := setRadio(ctx, p, c.mode, uint64(c.rate), bandwidth, bandwidth, hz, hz, gains(plan.rxGain),
		gains(plan.txGain)); err != nil {
		return nil, port.Failure(err)
	}
	if err := p.Chip().Loopback(plan.internal); err != nil {
		return nil, port.Failure(err)
	}
	test, err := readBack(p)
	if err != nil {
		return nil, port.Failure(err)
	}
	test.FreqHz, test.Config, test.Path, test.DurationMs = hz, c.name, plan.path, plan.durationMs

	// The pulse of each transmit channel, the packet set by set.
	sets := d.SetsMax(c.txMask, c.rxMask)
	txN := channelsOf(c.txMask)
	columns, err := pulseColumns(len(txN), sets)
	if err != nil {
		return nil, port.Failure(err)
	}
	packet := make([]complex64, 0, sets*len(columns))
	for s := range sets {
		for _, column := range columns {
			packet = append(packet, column[s])
		}
	}

	// The run, then each receive channel's figures.
	result, err := d.Run(ctx, iq.DuplexRun{TxMask: c.txMask, RxMask: c.rxMask, Tx: packet, Packets: plan.packets,
		Batches: plan.batches, Duration: plan.duration, Clip: loopdelayClipLevel * pulseFullScale, Batch: batch})
	if err != nil {
		return nil, err
	}
	fill(test, result, sets)
	if plan.data {
		for _, b := range result.Batches {
			test.BatchReplies = append(test.BatchReplies, uint32(b.Count))
		}
	}
	estimate, err := newDelay(sets, sets)
	if err != nil {
		return nil, port.Failure(err)
	}
	for k, number := range channelsOf(c.rxMask) {
		own, other := columns[0], []complex64(nil)
		if len(columns) == pulseChannelsMax {
			own, other = columns[number-1], columns[2-number]
		}
		ch, err := channelFigures(ctx, estimate, own, other, result, k, sets, test.RateHz, plan.data)
		if err != nil {
			return nil, port.Failure(err)
		}
		ch.Rx = number
		test.Channels = append(test.Channels, ch)
	}
	return test, nil
}

// channelsOf returns a mask's channels' numbers, 1 and 2, in order.
func channelsOf(mask uint32) []uint32 {
	var out []uint32
	for n := range uint32(pulseChannelsMax) {
		if mask&(1<<n) != 0 {
			out = append(out, n+1)
		}
	}
	return out
}

// readBack returns a test with the chip's settings as it reads them back:
// the rate, the bandwidths, the LOs and the first channel's gains.
func readBack(p *port.Port) (*api.LoopdelayTest, error) {
	test := &api.LoopdelayTest{}
	for _, s := range []struct {
		d       chip.Direction
		setting api.Setting
		hz      *uint64
		gain    *int32
	}{
		{chip.RX, api.Setting_SETTING_RATE, &test.RateHz, nil},
		{chip.RX, api.Setting_SETTING_BANDWIDTH, &test.RxBandwidthHz, nil},
		{chip.TX, api.Setting_SETTING_BANDWIDTH, &test.TxBandwidthHz, nil},
		{chip.RX, api.Setting_SETTING_LO, &test.RxLoHz, nil},
		{chip.TX, api.Setting_SETTING_LO, &test.TxLoHz, nil},
		{chip.RX, api.Setting_SETTING_GAIN, nil, &test.RxGainMdb},
		{chip.TX, api.Setting_SETTING_GAIN, nil, &test.TxGainMdb},
	} {
		r, err := rxtx.Get(p, s.d, s.setting)
		if err != nil {
			return nil, err
		}
		if s.hz != nil {
			*s.hz = hzOf(r)
		} else {
			*s.gain = r.GetGainMdb()[0]
		}
	}
	return test, nil
}

// fill sets a test's counts from the run's result, sets sets a packet.
func fill(test *api.LoopdelayTest, r iq.DuplexResult, sets int) {
	test.Sets, test.ElapsedMs = uint32(sets), uint32(r.Elapsed.Milliseconds())
	test.Packets, test.Summed, test.Lost = uint32(r.Sent), uint32(r.Summed), uint32(r.Lost)
	test.Refused, test.Drained, test.Batches = uint32(r.Refused), uint32(r.Drained), uint32(len(r.Batches))
	test.PerSecond = uint32(r.PerSecond)
	test.End = loopdelayDone
	if r.End == iq.DuplexTimeUp {
		test.End = loopdelayTime
	}
}

// channelFigures returns receive channel k's figures from the run's
// result: the delay and the fit of the sum of all against own (other the
// other channel's pulse, or nil), the batches' delays' spread and
// standard error, the peak and the clipping; with data, the finished
// data: each batch's delay and phase, the first reply, the mean and the
// mean's correlation. A sum without the pulse leaves the delay's figures
// out. Returns an error but no peak's or no solution's, or ctx's once it
// is done.
func channelFigures(ctx context.Context, estimate *delay, own, other []complex64, r iq.DuplexResult, k, sets int,
	rate uint64, data bool) (*api.LoopdelayChannel, error) {
	// The peak and the clipping of the replies summed.
	ch := &api.LoopdelayChannel{}
	if r.Summed > 0 {
		ch.PeakFs = r.Peaks[k] / pulseFullScale
		ch.PeakDbfs = db(ch.PeakFs)
		ch.Clipped = float64(r.Clipped[k]) / float64(r.Summed*sets)
		ch.Clipping = ch.Clipped > loopdelayClipShare
	}

	// The fit of the sum of all, and the data it was found from.
	if r.Summed == 0 {
		return ch, nil
	}
	fit, err := estimate.Measure(own, other, r.Means[k])
	if errors.Is(err, errNoPeak) || errors.Is(err, errSingular) {
		return ch, nil
	}
	if err != nil {
		return nil, err
	}
	if data {
		ch.ReplyRe, ch.ReplyIm = shares(r.First[k])
		ch.MeanRe, ch.MeanIm = shares(r.Means[k])
		ch.CorrelationLags = estimate.Correlation(own, r.Means[k])
	}
	nsPerSet := loopdelayNsPerS / float64(rate)
	ch.Measured, ch.DelaySets, ch.DelayNs = uint32(r.Summed), fit.sets, fit.sets*nsPerSet
	ch.Correlation, ch.GainDb, ch.PhaseDeg, ch.SnrDb = fit.peak, fit.gainDB, fit.phaseDeg, fit.snrDB
	ch.ImageDb, ch.GainImbalanceDb, ch.PhaseImbalanceDeg = fit.imageDB, fit.gainImbalanceDB, fit.phaseImbalanceDeg
	ch.DcDbfs, ch.StrayDb = fit.dcDBFS, fit.strayDB

	// Each batch's delay, their spread and standard error.
	fits, err := batchFits(ctx, own, other, r.Batches, k, sets)
	if err != nil {
		return nil, err
	}
	var delays []float64
	for _, f := range fits {
		if !math.IsNaN(f.sets) {
			delays = append(delays, f.sets)
		}
		if data {
			ch.BatchDelaysSets = append(ch.BatchDelaysSets, f.sets)
			ch.BatchPhasesDeg = append(ch.BatchPhasesDeg, f.phaseDeg)
		}
	}
	ch.Batches = uint32(len(delays))
	if s, err := statsOf(delays); err == nil {
		ch.DeviationSets, ch.MinSets, ch.MaxSets = s.deviation, s.min, s.max
		ch.DeviationNs = s.deviation * nsPerSet
	}
	if se, err := standardError(delays); err == nil {
		ch.StandardErrorSets, ch.StandardErrorNs = se, se*nsPerSet
	}
	return ch, nil
}

// batchFits returns the fit of receive channel k's sum in each batch, in
// order, a batch without the pulse's delay and phase NaN: the batches
// shared among a worker a core, each with its own estimate, ctx checked
// before each batch. Returns an error but no peak's or no solution's, or
// ctx's once it is done.
func batchFits(ctx context.Context, own, other []complex64, batches []iq.DuplexBatch, k,
	sets int) ([]delayFit, error) {
	// The workers, each taking the next batch until none is left.
	fits := make([]delayFit, len(batches))
	workers := min(runtime.NumCPU(), len(batches))
	errs := make([]error, workers)
	var next sync.Mutex
	taken := 0
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			estimate, err := newDelay(sets, sets)
			if err != nil {
				errs[w] = err
				return
			}
			for {
				next.Lock()
				b := taken
				taken++
				next.Unlock()
				if b >= len(batches) || ctx.Err() != nil {
					return
				}
				f, err := estimate.Measure(own, other, batches[b].Means[k])
				switch {
				case errors.Is(err, errNoPeak) || errors.Is(err, errSingular):
					f = delayFit{sets: math.NaN(), phaseDeg: math.NaN()}
				case err != nil:
					errs[w] = err
					return
				}
				fits[b] = f
			}
		})
	}
	wg.Wait()

	// The first error, or ctx's.
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return fits, nil
}

// shares returns z's real and imaginary parts in shares of full scale.
func shares(z []complex64) (re, im []float32) {
	re, im = make([]float32, len(z)), make([]float32, len(z))
	for i, v := range z {
		re[i], im[i] = real(v)/pulseFullScale, imag(v)/pulseFullScale
	}
	return re, im
}
