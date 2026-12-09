//
// register.go: the self-tests' requests: loopback and tone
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

// Both drive the chip's test generator through the driver, and need init;
// the chip has one generator, so a tone replaces the PRBS and the other
// way round. Each handler checks its words before it touches the chip.

package selftest

import (
	"zesdr-server/api"
	"zesdr-server/internal/control"
	"zesdr-server/internal/radio/chip"
	"zesdr-server/internal/radio/iq"
	"zesdr-server/internal/radio/port"
)

const (
	// fractionMax is a tone's highest frequency, in 32nds of the sample
	// rate, from 1.
	fractionMax = 4
	// levelMax and levelStep are a tone's levels below full scale, in dB.
	levelMax, levelStep = 18, 6
	// channelsAll is both channels' bits, the default.
	channelsAll = 3
	// maskChannel is the driver's mask of one channel's I and Q, shifted
	// by twice the channel's index; a channel without its bit is masked.
	maskChannel = 0x3
)

// targets are tone's targets as the driver's modes and as the replies
// name them.
var targets = map[api.ToneTarget]struct {
	mode uint32
	name string
}{
	api.ToneTarget_TONE_TARGET_TX: {chip.BistInjectTX, "tx"},
	api.ToneTarget_TONE_TARGET_RX: {chip.BistInjectRX, "rx"},
}

// Register adds the self-tests' handlers to r.
func Register(r *control.Registry, p *port.Port) {
	// The chip's digital loopback.
	control.Handle(r, func(_ *control.Call, req *api.ClientMessage_Loopback) (*api.Response_Loopback, error) {
		on := req.Loopback.GetOn()
		if err := p.Chip().Loopback(on); err != nil {
			return nil, port.Failure(err)
		}
		return &api.Response_Loopback{Loopback: &api.LoopbackReply{Loopback: on}}, nil
	})

	// The test tone, and off.
	control.Handle(r, func(_ *control.Call, req *api.ClientMessage_Tone) (*api.Response_Tone, error) {
		reply, err := tone(p, req.Tone)
		return &api.Response_Tone{Tone: reply}, err
	})
	control.Handle(r, func(*control.Call, *api.ClientMessage_ToneOff) (*api.Response_ToneOff, error) {
		if err := p.Chip().Tone(chip.BistOff, 0, 0, 0); err != nil {
			return nil, port.Failure(err)
		}
		return &api.Response_ToneOff{ToneOff: &api.ToneReply{Tone: "off"}}, nil
	})

	// The delay from TX to RX, through the IQ stream: none on a build
	// without it (ARCH-131, ARCH-142).
	d, err := iq.NewDuplex(p)
	if err != nil {
		return
	}
	control.Handle(r, func(call *control.Call, req *api.ClientMessage_Loopdelay) (*api.Response_Loopdelay, error) {
		reply, err := loopdelay(call.Context(), call.Progress, p, d, req.Loopdelay)
		if err != nil {
			return nil, err
		}
		return &api.Response_Loopdelay{Loopdelay: reply}, nil
	})
}

// tone puts the chip's test tone into the target's path at fraction 32nds
// of the sample rate, levelDB below full scale, on the channels' bits (0:
// both). Returns the reply, or the reply's error.
func tone(p *port.Port, req *api.ToneRequest) (*api.ToneReply, error) {
	// The words.
	target, ok := targets[req.GetTarget()]
	fraction, level, channels := req.GetFraction(), req.GetLevelDb(), req.GetChannels()
	if channels == 0 {
		channels = channelsAll
	}
	switch {
	case !ok:
		return nil, port.Invalid("tone %v: tx or rx", req.GetTarget())
	case fraction < 1 || fraction > fractionMax:
		return nil, port.Invalid("a fraction of %d: 1 to %d 32nds of the sample rate", fraction, fractionMax)
	case level > levelMax || level%levelStep != 0:
		return nil, port.Invalid("a level of %d dB: 0, 6, 12 or 18", level)
	case channels > channelsAll:
		return nil, port.Invalid("channels %d: 1 to %d", channels, channelsAll)
	}

	// The driver's mask: I and Q of every channel without its bit.
	var mask uint32
	for n := range chip.ChannelCount {
		if channels&(1<<n) == 0 {
			mask |= maskChannel << (2 * n)
		}
	}
	if err := p.Chip().Tone(target.mode, fraction-1, level, mask); err != nil {
		return nil, port.Failure(err)
	}
	return &api.ToneReply{Tone: target.name, Fraction: &fraction, LevelDb: &level, Channels: &channels}, nil
}
