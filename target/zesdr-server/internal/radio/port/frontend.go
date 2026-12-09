//
// frontend.go: the data port's clocks and the sample rates they take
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

// The fastest DATA_CLK the build is timed for is read from the running
// board once, at New (ARCH-029, ARCH-132), and fixed for the server's
// life. DATA_CLK follows the sample rate by the mode, as no-OS's clock
// chain reckons it for the LVDS port: twice the rate in 1R1T and four
// times it in 2R2T; the port's clock, rfic, is half of it. A rate is
// checked against the chip's limits and the build's before anything is
// written.

package port

import (
	"fmt"
	"strings"

	"zesdr-server/api"
	"zesdr-server/internal/radio/chip"
	"zesdr-server/internal/regs"
)

const (
	// RateFastestHz is the AD9361's fastest sample rate (REQ-RAD-003).
	RateFastestHz = 61_440_000
	// RateSlowestHz is the design's slowest sample rate (ARCH-029): the
	// chip's slowest without its FIR filter, its ADC's 25 MHz over its
	// half-band filters' 12, rounded up.
	RateSlowestHz = 2_083_334
	// cyclesPerSample is DATA_CLK's cycles a channel's sample takes on
	// the LVDS port, and rfic's ratio to DATA_CLK (ARCH-132).
	cyclesPerSample = 2
)

// readClockMax reads the fastest DATA_CLK the build is timed for,
// rfic_clock_max_hz. Returns it, or an error for a build that names none.
func readClockMax(rfic *regs.Rfic) (uint32, error) {
	hz := rfic.ClockMaxHz.Read()
	if hz == 0 {
		return 0, fmt.Errorf("rfic_clock_max_hz 0: the build names no fastest DATA_CLK")
	}
	return hz, nil
}

// portClock returns the port's clock, rfic, at a sample rate of hz in
// mode: a clock a channel's sample (ARCH-021).
func portClock(hz uint32, mode api.Mode) uint64 {
	clock := uint64(hz)
	if mode == api.Mode_MODE_2R2T {
		clock *= chip.ChannelCount
	}
	return clock
}

// dataClock returns DATA_CLK at a sample rate of hz in mode: twice the
// port's clock (ARCH-132).
func dataClock(hz uint32, mode api.Mode) uint64 {
	return portClock(hz, mode) * cyclesPerSample
}

// ClockMaxHz returns the fastest DATA_CLK the build is timed for, as New
// read it.
func (p *Port) ClockMaxHz() uint32 {
	return p.clockMaxHz
}

// CheckRate refuses a sample rate of hz in mode that the chip or the build
// cannot take: above RateFastestHz, below RateSlowestHz, or whose DATA_CLK
// in mode lies above the build's ClockMaxHz. It writes nothing, and runs
// before a rate is set. Returns nil, or an INVALID_ARGUMENT failure whose
// reason names the limit.
func (p *Port) CheckRate(hz uint32, mode api.Mode) error {
	switch clock := dataClock(hz, mode); {
	case hz > RateFastestHz:
		return Invalid("%d Hz is above the AD9361's %d Hz", hz, RateFastestHz)
	case hz < RateSlowestHz:
		return Invalid("%d Hz is below the AD9361's %d Hz without its FIR filter", hz, RateSlowestHz)
	case clock > uint64(p.clockMaxHz):
		return Invalid("%d Hz in %s needs a DATA_CLK of %d Hz, above this build's %d Hz",
			hz, strings.ToUpper(modeNames[mode]), clock, p.clockMaxHz)
	}
	return nil
}

// RateMax returns the fastest sample rate CheckRate takes in mode, 0 where
// it takes none (a build whose DATA_CLK cannot reach RateSlowestHz's).
func (p *Port) RateMax(mode api.Mode) uint32 {
	// The build's limit as a rate, then the chip's.
	hz := uint64(p.clockMaxHz) / dataClock(1, mode)
	hz = min(hz, RateFastestHz)
	if hz < RateSlowestHz {
		return 0
	}
	return uint32(hz)
}
