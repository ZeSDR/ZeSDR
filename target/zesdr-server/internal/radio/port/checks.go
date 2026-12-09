//
// checks.go: the data port's checks: eye, prbs and port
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

// eye sweeps the gateware's receive delay over its taps on the chip's
// pattern, the tap put back; prbs runs the chip's pattern against the
// gateware's check, of a length or open-ended; port shows the port's
// registers and captures 16 received samples. Each needs init: the chip
// sends no pattern and no samples without it.

package port

import (
	"context"
	"errors"
	"fmt"
	"syscall"
	"time"

	"zesdr-server/api"
	"zesdr-server/internal/radio/chip"
	"zesdr-server/internal/regs"
)

const (
	// EyeWords is a tap's test by default.
	EyeWords = 1_000_000
	// captureTime is a capture's 16 words' time: well under 1 ms at the
	// slowest DATA_CLK.
	captureTime = time.Millisecond
	// captureStart is rfic_capture's value that asks for a capture.
	captureStart = 1
	// captureTaken is rfic_capture_taken's value of a capture kept whole.
	captureTaken = 1
)

// patternNames are the patterns as the replies name them.
var patternNames = map[chip.Pattern]string{
	chip.PatternRx: "rx", chip.PatternLoopback: "loopback", chip.PatternTx: "tx",
}

// prbsPatterns are prbs_start's modes as the chip's patterns.
var prbsPatterns = map[api.PrbsMode]chip.Pattern{
	api.PrbsMode_PRBS_MODE_RX: chip.PatternRx, api.PrbsMode_PRBS_MODE_LOOPBACK: chip.PatternLoopback,
}

// Eye tests each of the gateware's receive delay taps over words words
// (0: EyeWords) on the chip's pattern, a test that does not finish
// counting all its words as errors, and puts the tap back. Needs init.
// Returns the reply, or ctx's error or the chip's, everything put back.
func (p *Port) Eye(ctx context.Context, words uint32) (*api.EyeReply, error) {
	// The driver, the words, the pattern.
	if !p.chip.Initialized() {
		return nil, chip.ErrNotInitialized
	}
	if words == 0 {
		words = EyeWords
	}
	k, err := p.beginTest(ctx, chip.PatternRx)
	if err != nil {
		return nil, err
	}

	// Each tap, then the tap as it was.
	rfic := &p.blocks.Rfic
	tap := rfic.RxDelay.Read()
	reply := &api.EyeReply{Words: uint64(words), TapFs: rfic.TapFs.Read()}
	for t := range uint32(regs.RficIdelayTaps) {
		rfic.RxDelay.Write(t)
		r, err := p.runTest(ctx, words, RateSlowestHz)
		if err != nil {
			rfic.RxDelay.Write(tap)
			return nil, errors.Join(err, p.endTest(ctx, k, false))
		}
		if !r.Done {
			r.Errors = uint64(words)
		}
		reply.Errors = append(reply.Errors, r.Errors)
	}
	rfic.RxDelay.Write(tap)
	return reply, p.endTest(ctx, k, false)
}

// Prbs starts the chip's pattern of mode against the gateware's check:
// over words words with both directions on for the run, everything put
// back and the chip's test modes off after it; or, for words 0,
// open-ended with the directions as they are, until StopPrbs. Needs init.
// Returns the reply; ETIMEDOUT for a test that did not finish.
func (p *Port) Prbs(ctx context.Context, mode api.PrbsMode, words uint32) (*api.PrbsReply, error) {
	// The mode, the driver.
	pt, ok := prbsPatterns[mode]
	if !ok {
		return nil, fmt.Errorf("prbs mode %v: rx or loopback: %w", mode, syscall.EINVAL)
	}
	if !p.chip.Initialized() {
		return nil, chip.ErrNotInitialized
	}
	name := patternNames[pt]

	// Open-ended: the pattern, and the test started.
	if words == testOpenEnded {
		if err := p.pattern(pt); err != nil {
			return nil, err
		}
		p.startTest(testOpenEnded)
		running := true
		return &api.PrbsReply{Mode: &name, Running: &running}, nil
	}

	// Of a length, with what it set given back.
	k, err := p.beginTest(ctx, pt)
	if err != nil {
		return nil, err
	}
	r, err := p.runTest(ctx, words, RateSlowestHz)
	if end := p.endTest(ctx, k, true); err == nil {
		err = end
	}
	if err == nil && !r.Done {
		err = fmt.Errorf("the test did not finish: no DATA_CLK? %w", syscall.ETIMEDOUT)
	}
	if err != nil {
		return nil, err
	}
	reply := prbsCounts(r)
	reply.Mode = &name
	return reply, nil
}

// PrbsTx puts the chip's pattern into its transmit path, unchecked, until
// StopPrbs. Needs init.
func (p *Port) PrbsTx() (*api.PrbsReply, error) {
	if !p.chip.Initialized() {
		return nil, chip.ErrNotInitialized
	}
	if err := p.pattern(chip.PatternTx); err != nil {
		return nil, err
	}
	name := patternNames[chip.PatternTx]
	return &api.PrbsReply{Mode: &name}, nil
}

// StopPrbs stops the test and the chip's test modes, and returns the
// test's counts.
func (p *Port) StopPrbs() (*api.PrbsReply, error) {
	reply := prbsCounts(p.StopTest())
	return reply, p.pattern(chip.PatternOff)
}

// PortState reads the port's registers and captures its next 16 received
// samples; none without a data clock.
func (p *Port) PortState() *api.PortReply {
	// The registers.
	rfic := &p.blocks.Rfic
	reply := &api.PortReply{
		DataClkHz: uint64(rfic.DataClkHz.Read()), TxSource: rfic.TxSource.Read(), TxAmp: rfic.TxAmp.Read(),
		Enable: rfic.Enable.Read(), RxDelay: rfic.RxDelay.Read(), TapFs: rfic.TapFs.Read(),
		FrameErrors: p.ReadTest().FrameErrors, TurnSlips: p.turnSlips.Read(),
	}

	// The capture: refused without a data clock, or not yet whole.
	rfic.Capture.Write(captureStart)
	time.Sleep(captureTime)
	if rfic.CaptureTaken.Read() != captureTaken {
		return reply
	}
	for k := range uint32(regs.RficCaptureWords) {
		rfic.CaptureIndex.Write(k)
		w := &rfic.CaptureWord
		reply.Samples = append(reply.Samples, &api.PortSample{Channel: w.Ch.Get(), I: w.I.Get(), Q: w.Q.Get(),
			FrameError: w.FrameBad.Get() != 0})
	}
	return reply
}

// prbsCounts returns a test's counts as prbs's reply.
func prbsCounts(r Result) *api.PrbsReply {
	words, faults, done := r.Words, r.Errors, r.Done
	return &api.PrbsReply{Words: &words, Errors: &faults, Done: &done}
}
