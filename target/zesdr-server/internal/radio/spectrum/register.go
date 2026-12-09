//
// register.go: the spectrum engine's requests and its watcher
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

// Each handler checks its words before it writes a register; a scan's ten
// settings are written with the bands last and committed together by
// spectrum_engine_apply (ARCH-078).

package spectrum

import (
	"syscall"

	"zesdr-server/api"
	"zesdr-server/internal/control"
	"zesdr-server/internal/radio/chip"
	"zesdr-server/internal/radio/port"
)

// Register adds the fast-lock profiles' handler to r, the chip's, and the
// spectrum engine's handlers, and to p the watcher that stops the scan
// when its bands change; on a build without the spectrum engine its
// handlers and its watcher none (ARCH-131).
func Register(r *control.Registry, p *port.Port) {
	// A band's LO, stored as a fast-lock profile.
	control.Handle(r, func(_ *control.Call, req *api.ClientMessage_Fastlock) (*api.Response_Fastlock, error) {
		reply, err := fastlock(p, req.Fastlock.GetSlot(), req.Fastlock.GetHz())
		return &api.Response_Fastlock{Fastlock: reply}, err
	})

	// Nothing more of a block the build leaves out.
	if p.Blocks().SpectrumEngine == nil {
		return
	}
	e := &engine{p: p, regs: p.Blocks().SpectrumEngine}
	p.Watch(func(c port.Change) {
		if c != port.ChangeTransmitOff && e.running() {
			e.stop()
		}
	})

	// The registers and counts.
	control.Handle(r, func(*control.Call, *api.ClientMessage_SpectrumGet) (*api.Response_SpectrumGet, error) {
		return &api.Response_SpectrumGet{SpectrumGet: e.reply()}, nil
	})

	// The scan started.
	control.Handle(r, func(call *control.Call, req *api.ClientMessage_SpectrumStart) (*api.Response_SpectrumStart, error) {
		if err := e.start(call, req.SpectrumStart); err != nil {
			return nil, err
		}
		return &api.Response_SpectrumStart{SpectrumStart: e.reply()}, nil
	})

	// The scan stopped, the tracking loops on again.
	control.Handle(r, func(*control.Call, *api.ClientMessage_SpectrumStop) (*api.Response_SpectrumStop, error) {
		e.stop()
		if p.Chip().Initialized() {
			if err := p.Chip().Tracking(true); err != nil {
				return nil, port.Failure(err)
			}
		}
		return &api.Response_SpectrumStop{SpectrumStop: e.reply()}, nil
	})
}

// fastlock tunes p's receive LO to hz and stores it as profile slot, the
// scan's band slot. Needs init. A scan stops, as its LO moves.
func fastlock(p *port.Port, slot uint32, hz uint64) (*api.FastlockReply, error) {
	// The profile, the LO, the driver.
	c := p.Chip()
	if slot >= uint32(chip.FastlockProfiles()) {
		return nil, control.Fail(api.Error_INVALID_ARGUMENT, syscall.EINVAL,
			"fast-lock slot %d: 0 to %d", slot, chip.FastlockProfiles()-1)
	}
	if hz < chip.MinLOHz || hz > chip.MaxLOHz {
		return nil, control.Fail(api.Error_INVALID_ARGUMENT, syscall.EINVAL,
			"LO %d Hz: %d to %d", hz, uint64(chip.MinLOHz), uint64(chip.MaxLOHz))
	}
	if !c.Initialized() {
		return nil, port.Failure(chip.ErrNotInitialized)
	}

	// The LO, then its profile.
	p.Notify(port.ChangeRxTuned)
	if err := c.SetLO(chip.RX, hz); err != nil {
		return nil, port.Failure(err)
	}
	if err := c.StoreFastlock(slot); err != nil {
		return nil, port.Failure(err)
	}
	return &api.FastlockReply{FrequencySlot: slot, RxLoHz: hz}, nil
}
