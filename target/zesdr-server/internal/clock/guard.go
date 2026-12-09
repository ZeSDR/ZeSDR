//
// guard.go: the floor under the clock, and the agreement on a jump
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

// The clock's guard against replies that would move it too far
// (ARCH-112). The floor is the highest
// synchronised time the clock has reached, carried on by the monotonic
// clock and saved in memory, /run/zesdr/clock-floor, at every reply taken,
// so that it holds across a restart of the server within a boot, whatever
// the system clock reads: no reply below the floor less MaxStepBack is
// taken, so that steps back do not add up. A reply more than
// MaxStepForward above the floor is a jump, taken only when jumpReplies
// replies in a row, spread over at least jumpSpan, agree on it. Without a
// floor, as at every boot, the memory being new, the clock is unset and
// takes every reply, which becomes the floor. clock_reset clears the
// floor, should a jump have been forged.

package clock

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"zesdr-server/internal/config"
)

// The bounds: a step back below the floor, a jump forward above it
// (CLOCK_MAX_STEP_BACK and its counterpart, ARCH-112).
const (
	MaxStepBack    = time.Hour
	MaxStepForward = time.Hour
)

// A jump is taken when jumpReplies replies in a row, over at least
// jumpSpan, agree on it; while one awaits agreement, rounds come every
// jumpSpacing, so that three take ten minutes.
const (
	jumpReplies = 3
	jumpSpan    = 10 * time.Minute
	jumpSpacing = 5 * time.Minute
)

// The floor's file: what is read of it, one number, and its mode.
const (
	floorFileSize = 64
	floorFileMode = 0o644
)

// The guard's verdicts on a reply it does not take.
var (
	errBelowFloor        = errors.New("below the floor")
	errAwaitingAgreement = errors.New("a jump forward awaiting agreement")
)

// guard is the floor and the jump forward that awaits agreement.
type guard struct {
	// files writes the floor's file in memory, files.ClockFloor.
	files config.Paths
	// have says whether there is a floor; the floor at an instant t of the
	// system clock is remote plus the monotonic time from local to t.
	have          bool
	local, remote time.Time
	// first is the first reply of a jump awaiting agreement, count the
	// replies that agreed with it; count 0 for none.
	first candidate
	count int
}

// candidate is a reply's instant on the system clock, with its monotonic
// reading, and its time.
type candidate struct {
	local, remote time.Time
}

// load reads the floor saved in files.ClockFloor, as it stood at now: a
// missing file is no floor, one that does not hold a positive number of
// seconds is logged and no floor.
func (g *guard) load(files config.Paths, now time.Time) {
	g.files = files
	path := files.ClockFloor
	seconds, err := readFloor(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		slog.Error("clock: the floor's file not taken", "file", path, "reason", err)
	default:
		g.have, g.local, g.remote = true, now, time.Unix(seconds, 0)
	}
}

// readFloor returns the seconds of UTC in the floor's file at path, a
// positive number.
func readFloor(path string) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, floorFileSize+1))
	if err != nil {
		return 0, err
	}
	seconds, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	if err != nil || seconds <= 0 || len(data) > floorFileSize {
		return 0, fmt.Errorf("no positive number of seconds of at most %d bytes", floorFileSize)
	}
	return seconds, nil
}

// floor returns the floor at now.
func (g *guard) floor(now time.Time) time.Time {
	return g.remote.Add(now.Sub(g.local))
}

// judge returns nil for a reply of time remote at now that is taken: any
// without a floor, else one no lower than the floor less
// MaxStepBack and no higher than the floor and MaxStepForward, or a jump
// that agrees with the replies before it. A reply below is errBelowFloor,
// a jump not yet agreed errAwaitingAgreement.
func (g *guard) judge(now, remote time.Time) error {
	// No floor, the clock unset: taken.
	if !g.have {
		g.count = 0
		return nil
	}

	// Below the floor, or within the bounds.
	floor := g.floor(now)
	if remote.Before(floor.Add(-MaxStepBack)) {
		g.count = 0
		return fmt.Errorf("%w: %v under the floor of %v", errBelowFloor, floor.Sub(remote), floor.UTC())
	}
	if !remote.After(floor.Add(MaxStepForward)) {
		g.count = 0
		return nil
	}

	// A jump: agreed with the first of its run, carried on, or a new run.
	if g.count > 0 {
		expected := g.first.remote.Add(now.Sub(g.first.local))
		if d := remote.Sub(expected); d > agreement || d < -agreement {
			g.count = 0
		}
	}
	if g.count == 0 {
		g.first = candidate{local: now, remote: remote}
	}
	g.count++
	if g.count >= jumpReplies && now.Sub(g.first.local) >= jumpSpan {
		g.count = 0
		return nil
	}
	return fmt.Errorf("%w: %v above the floor, %d of %d replies over %v", errAwaitingAgreement,
		remote.Sub(floor), g.count, jumpReplies, jumpSpan)
}

// raise makes the floor the reply's time remote at now where that is
// higher, or always while there was none, and saves it in memory.
func (g *guard) raise(now, remote time.Time) error {
	if !g.have || remote.After(g.floor(now)) {
		g.have, g.local, g.remote = true, now, remote
	}
	line := strconv.FormatInt(g.floor(now).Unix(), 10) + "\n"
	return g.files.WriteFile(g.files.ClockFloor, []byte(line), floorFileMode)
}

// clear removes the floor and its file, and the jump that
// awaits agreement.
func (g *guard) clear() error {
	g.have, g.count = false, 0
	if err := g.files.Remove(g.files.ClockFloor); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
