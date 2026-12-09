//
// engine.go: the spectrum engine's registers: a scan checked and started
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

// A scan needs the chip in 1R1T, a fast-lock profile stored for each band
// when it hops, and slot 3 bound; its blocks lie within the spectrum and a
// block within a payload of slot 3. Without blocks it sends the whole
// spectrum in 16 bits, in the fewest blocks, a power of two, that fit.

package spectrum

import (
	"errors"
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
	// applyCommit is spectrum_engine_apply's bit: the ten settings as they
	// stand.
	applyCommit = 1
	// stopInForce is the time a stop takes to be in force after its
	// commit.
	stopInForce = 10 * time.Microsecond
	// scaleLinear is spectrum_engine_scale's value of the linear scale;
	// 0 is log2's.
	scaleLinear = 1
	// scaleLog2Name and scaleLinearName are the scales in the replies.
	scaleLog2Name, scaleLinearName = "log2", "linear"
)

// engine is the spectrum engine on the port's blocks.
type engine struct {
	p    *port.Port
	regs *regs.SpectrumEngine
}

// settings are a scan's ten settings.
type settings struct {
	bands, dwell, delay, scanWait           uint32
	start, size, count, width, scale, shift uint32
}

// running says whether a scan runs: its committed bands are not 0.
func (e *engine) running() bool {
	return e.regs.Bands.Read() != 0
}

// stop stops the scan: bands 0, committed, which takes effect at once.
func (e *engine) stop() {
	e.regs.Bands.Write(0)
	e.regs.Apply.Write(applyCommit)
	time.Sleep(stopInForce)
}

// points returns the spectrum's points, from the gateware's FFT size.
func (e *engine) points() uint32 {
	return 1 << e.regs.FftSize.Read()
}

// reply returns the registers and the counts.
func (e *engine) reply() *api.SpectrumReply {
	r := e.regs
	scale := scaleLog2Name
	if r.Scale.Read() == scaleLinear {
		scale = scaleLinearName
	}
	return &api.SpectrumReply{
		FftSize: r.FftSize.Read(), Points: e.points(), Running: e.running(), Bands: r.Bands.Read(),
		Dwell: r.Dwell.Read(), Delay: r.Delay.Read(), ScanWait: r.ScanWait.Read(),
		BlockStart: r.BlockStart.Read(), BlockSize: r.BlockSize.Read(), BlockCount: r.BlockCount.Read(),
		Width: r.Width.Read(), Scale: scale, Shift: r.Shift.Read(),
		Frames: r.Frames.Read(), Skipped: r.Skipped.Read(), Unsent: r.Unsent.Read(), Lost: r.Lost.Read(),
		Band: r.Band.Read(),
	}
}

// start checks the request against the gateware, the lease and slot 3,
// then starts the scan: receive on, for hopping the tracking loops off and
// the profiles on the pins, the bands last and the ten committed together.
// Returns the reply's error; a refusal writes nothing.
func (e *engine) start(call *control.Call, req *api.SpectrumStartRequest) error {
	// The settings, checked.
	s, err := e.settings(req)
	if err != nil {
		return err
	}
	if err := e.ready(s.bands); err != nil {
		return err
	}

	// The scan under way stopped, the nine settings, receive on.
	e.stop()
	r := e.regs
	for _, w := range []struct {
		reg   regs.Register32
		value uint32
	}{
		{r.Dwell, s.dwell}, {r.Delay, s.delay}, {r.ScanWait, s.scanWait}, {r.BlockStart, s.start},
		{r.BlockSize, s.size}, {r.BlockCount, s.count}, {r.Width, s.width}, {r.Scale, s.scale},
		{r.Shift, s.shift},
	} {
		w.reg.Write(w.value)
	}
	c := e.p.Chip()
	was := e.p.Enabled()
	err = e.p.SetEnable(call.Context(), was|port.EnableRx)

	// Hopping: the tracking loops off (REQ-SPE-001), the profiles on the
	// pins; on a failure the tracking and the directions as they were.
	if err == nil && s.bands > 1 {
		err = c.Tracking(false)
	}
	if err == nil && s.bands > 1 {
		err = c.RecallFastlock(0)
	}
	if err != nil {
		return port.Failure(errors.Join(err, c.Tracking(true), e.p.SetEnable(call.Context(), was)))
	}

	// The bands last, the ten committed together (ARCH-078).
	r.Bands.Write(s.bands)
	r.Apply.Write(applyCommit)
	return nil
}

// ready refuses a scan the radio is not set up for: no driver, not 1R1T,
// a hopping band's profile not stored, slot 3 off.
func (e *engine) ready(bands uint32) error {
	c := e.p.Chip()
	if !c.Initialized() {
		return port.Failure(chip.ErrNotInitialized)
	}
	if mode, _, _ := e.p.Mode(); mode != api.Mode_MODE_1R1T {
		return control.Fail(api.Error_FAILED_PRECONDITION, syscall.EINVAL,
			"the spectrum engine needs 1R1T: init 1r1t RX TX")
	}
	for b := uint32(0); bands > 1 && b < bands; b++ {
		if !c.FastlockStored(b) {
			return control.Fail(api.Error_FAILED_PRECONDITION, syscall.EINVAL,
				"band %d's fast-lock profile is not stored in this lease: fastlock %d FREQ first", b, b)
		}
	}
	if !radionet.SlotOn(e.p.Blocks(), regs.SlotSpectrum) {
		return control.Fail(api.Error_FAILED_PRECONDITION, syscall.ENOTCONN,
			"slot %d is off: bind it first", regs.SlotSpectrum)
	}
	return nil
}

// settings checks the request's words against the spectrum's points and
// a payload of slot 3, and returns the ten settings.
func (e *engine) settings(req *api.SpectrumStartRequest) (settings, error) {
	points := e.points()
	s := settings{bands: req.GetBands(), dwell: req.GetDwell(), delay: req.GetDelay(), scanWait: req.GetScanWait()}

	// The bands and the dwell.
	if s.bands < 1 || s.bands > uint32(chip.FastlockProfiles()) {
		return s, port.Invalid("%d bands: 1 to %d", s.bands, chip.FastlockProfiles())
	}
	if uint64(s.delay)+uint64(points) > uint64(s.dwell) {
		return s, port.Invalid("a dwell of %d samples holds no frame of %d after a delay of %d", s.dwell, points, s.delay)
	}

	// The blocks: given, or the whole spectrum.
	payload := radionet.Payload(e.p.Blocks())
	if b := req.GetBlocks(); b != nil {
		if err := checkBlocks(b, points); err != nil {
			return s, err
		}
		s.start, s.size, s.count, s.width = b.GetStart(), b.GetSize(), b.GetCount(), b.GetWidth()
		if b.GetScale() == api.Scale_SCALE_LINEAR {
			s.scale, s.shift = scaleLinear, b.GetShift()
		}
	} else {
		s.start, s.width = 0, api.SpectrumWidthBits16
		s.count = wholeCount(points, payload)
		s.size = points / s.count
	}

	// Within the spectrum, and a block within a payload.
	if uint64(s.start)+uint64(s.size)*uint64(s.count) > uint64(points) {
		return s, port.Invalid("%d blocks of %d bins from bin %d pass the last bin, %d", s.count, s.size, s.start, points-1)
	}
	if uint64(api.SpectrumHeaderSize)+uint64(s.size)*uint64(binSize(s.width)) > uint64(payload) {
		return s, port.Invalid("a block of %d bins of %d bits is more than a payload of %d bytes", s.size, s.width, payload)
	}
	return s, nil
}

// checkBlocks refuses blocks' words out of their ranges.
func checkBlocks(b *api.SpectrumBlocks, points uint32) error {
	switch {
	case b.GetStart() >= points:
		return port.Invalid("bin %d: 0 to %d", b.GetStart(), points-1)
	case b.GetSize() < 1 || b.GetSize() > points:
		return port.Invalid("%d bins a block: 1 to %d", b.GetSize(), points)
	case b.GetCount() < 1 || b.GetCount() > api.SpectrumBlockCountMax:
		return port.Invalid("%d blocks: 1 to %d", b.GetCount(), api.SpectrumBlockCountMax)
	case b.GetWidth() != api.SpectrumWidthBits8 && b.GetWidth() != api.SpectrumWidthBits16:
		return port.Invalid("a width of %d bits: %d or %d", b.GetWidth(), api.SpectrumWidthBits8, api.SpectrumWidthBits16)
	case b.GetShift() > api.SpectrumShiftMax:
		return port.Invalid("a shift of %d: 0 to %d", b.GetShift(), api.SpectrumShiftMax)
	}
	return nil
}

// wholeCount returns the fewest blocks, a power of two, in which the whole
// spectrum of points bins of 16 bits fits payload; if none does, the last
// tried, which the check then refuses.
func wholeCount(points, payload uint32) uint32 {
	count := uint32(1)
	for api.SpectrumHeaderSize+points/count*api.SpectrumBin16Size > payload &&
		count < points && count*2 <= api.SpectrumBlockCountMax {
		count *= 2
	}
	return count
}

// binSize returns a bin's bytes at width bits.
func binSize(width uint32) uint32 {
	if width == api.SpectrumWidthBits8 {
		return api.SpectrumBin8Size
	}
	return api.SpectrumBin16Size
}
