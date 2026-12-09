//
// test.go: the data port's test: the chip's pattern and the gateware's check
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

// The chip sends its PRBS on the receive port, or loops the gateware's
// back through its transmit port, and the gateware counts the words that
// differ (REQ-RAD-009). A test switches both directions on and sets the
// pattern (beginTest), and puts back the directions, the transmit source
// and the chip's test registers after it (endTest); tune, eye and prbs
// share them. A test of a length waits for its end at the slowest clock
// the run may have, and ends at once when its call is cancelled.

package port

import (
	"context"
	"errors"
	"time"

	"zesdr-server/internal/radio/chip"
	"zesdr-server/internal/regs"
)

const (
	// testPoll is how often a test's end is looked at.
	testPoll = 100 * time.Microsecond
	// testSlack is a test's wait beyond its words.
	testSlack = 10 * time.Millisecond
	// testRun and testStop are rfic_run's values: the test runs while
	// set; testDone is rfic_done's bit of a finished test.
	testRun, testStop, testDone = 1, 0, 1
	// testWaitFactor is a test's wait over its words' time at the clock
	// it is given.
	testWaitFactor = 2
	// testOpenEnded is rfic_length's value of a test that runs until it
	// is stopped.
	testOpenEnded = 0
)

// Result is a test's counts, each extended to 64 bits (Count): the words
// compared, those that differed, the samples whose frame bits were wrong,
// and whether it finished its length.
type Result struct {
	Words, Errors, FrameErrors uint64
	Done                       bool
}

// testKept is what a test changes and puts back.
type testKept struct {
	modes  chip.TestModes
	source uint32
	enable Enable
}

// beginTest keeps what a test changes, switches both directions on and
// sets the chip's pattern pt. Returns what endTest puts back, or the
// error with everything put back.
func (p *Port) beginTest(ctx context.Context, pt chip.Pattern) (testKept, error) {
	// What the test changes, read first: an error here changes nothing.
	var k testKept
	var err error
	if k.modes, err = p.chip.TestModes(); err != nil {
		return k, err
	}
	k.source, k.enable = p.blocks.Rfic.TxSource.Read(), p.Enabled()

	// Both directions on, then the pattern; undone if either fails.
	err = p.BothOn(ctx)
	if err == nil {
		err = p.pattern(pt)
	}
	if err != nil {
		return k, errors.Join(err, p.endTest(ctx, k, false))
	}
	return k, nil
}

// endTest puts back what beginTest changed: the transmit source and the
// directions, then the chip's test registers as they were, or, with off,
// the chip's pattern off. Returns the joined failures.
func (p *Port) endTest(ctx context.Context, k testKept, off bool) error {
	p.blocks.Rfic.TxSource.Write(k.source)
	err := p.giveBack(ctx, k.enable)
	if off {
		return errors.Join(err, p.pattern(chip.PatternOff))
	}
	return errors.Join(err, p.chip.SetTestModes(k.modes))
}

// runTest runs the gateware's test of the port over words words, a word
// a clock of the port's clock rfic, at clockHz (half of DATA_CLK:
// ARCH-132), and returns its counts: Done false when it did not
// finish in twice the words' time at that clock and the slack. It ends at
// once, the test stopped, with ctx's error once ctx is done. words and
// clockHz are not 0.
func (p *Port) runTest(ctx context.Context, words, clockHz uint32) (Result, error) {
	// The start, then the end, looked at until the wait is over or the
	// call cancelled.
	p.startTest(words)
	wait := testWaitFactor*time.Duration(words)*time.Second/time.Duration(clockHz) + testSlack
	for start := time.Now(); time.Since(start) < wait; time.Sleep(testPoll) {
		if err := ctx.Err(); err != nil {
			return p.StopTest(), err
		}
		if r := p.ReadTest(); r.Done {
			return r, nil
		}
	}
	return p.ReadTest(), nil
}

// testRaw is a test's three counts as their registers hold them.
type testRaw struct {
	words, errors, frameErrors uint32
}

// startTest starts a test of words words, testOpenEnded for one that runs
// until StopTest. The gateware clears the test's counts only once the
// test starts, after its settle, so the counts the registers hold until
// then are the last test's: they are kept, the stop in force first so
// that they no longer move, and ReadTest counts from the clear.
func (p *Port) startTest(words uint32) {
	rfic := &p.blocks.Rfic
	p.stop()
	rfic.Length.Write(words)
	p.stale, p.cleared = p.readRaw(), false
	rfic.Run.Write(testRun)
}

// readRaw reads the test's three counts as their registers hold them.
func (p *Port) readRaw() testRaw {
	rfic := &p.blocks.Rfic
	return testRaw{rfic.Words.Read(), rfic.Errors.Read(), rfic.FrameErrors.Read()}
}

// ReadTest reads the running or last test's counts, extended to 64 bits.
// Until the gateware has cleared them at the test's start, which shows
// as rfic_done or as a count that left its stale value, the test has
// counted nothing: no read before the clear is taken as the counts' base.
func (p *Port) ReadTest() Result {
	// The clear looked for while it is not seen: the counts from 0
	// once it is.
	done := p.blocks.Rfic.Done.Read()&testDone != 0
	if !p.cleared {
		if !done && p.readRaw() == p.stale {
			return Result{}
		}
		p.cleared = true
		p.words.Zeroed()
		p.errors.Zeroed()
		p.frameErrors.Zeroed()
	}
	return Result{Words: p.words.Read(), Errors: p.errors.Read(), FrameErrors: p.frameErrors.Read(),
		Done: done}
}

// StopTest stops the test and returns its counts once the stop is in
// force (stop).
func (p *Port) StopTest() Result {
	p.stop()
	return p.ReadTest()
}

// stop stops the test and returns once the stop is in force: after the
// gateware's rfic_test_stop_ns, the time its last counts take to reach
// sys at the slowest port clock, counted from the stop's arrival.
func (p *Port) stop() {
	// The stop written, then read back: a write over GP0 is posted, and
	// the read returns only once the write has reached the register.
	p.blocks.Rfic.Run.Write(testStop)
	p.blocks.Rfic.Run.Read()
	time.Sleep(regs.RficTestStopNs * time.Nanosecond)
}

// pattern sets the chip's test sequence and the gateware's transmit
// source with it: the gateware's PRBS through the chip's loopback, else
// zeros where the PRBS was.
func (p *Port) pattern(pt chip.Pattern) error {
	switch {
	case pt == chip.PatternLoopback:
		p.blocks.Rfic.TxSource.Write(regs.RficTxPrbs)
	case p.blocks.Rfic.TxSource.Read() == regs.RficTxPrbs:
		p.blocks.Rfic.TxSource.Write(regs.RficTxZeros)
	}
	return p.chip.SetPattern(pt)
}

// giveBack switches the directions back to e after a test switched both
// on. Once ctx is done (the holder lost), transmit stays off and its
// synthesizer goes down, receive as e has it, written past the context's
// check (ARCH-107: nothing switches transmit on after the loss).
func (p *Port) giveBack(ctx context.Context, e Enable) error {
	if ctx.Err() == nil {
		return p.SetEnable(ctx, e)
	}
	return errors.Join(p.write(context.Background(), e&^EnableTx), p.chip.PowerTxSynth(chip.SynthDown))
}
