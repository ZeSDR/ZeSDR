//
// register.go: the downmixers' requests and their watcher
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

// A downmixer's channel, frequency and decimation are written at any time
// and applied together by its bit of dmx_apply (ARCH-077); its frequency
// is a step k of the receive rate / steps, its decimation a power of two.
// Each handler checks its words before it writes a register.

package downmix

import (
	"math"
	"syscall"

	"zesdr-server/api"
	"zesdr-server/internal/control"
	"zesdr-server/internal/radio/chip"
	"zesdr-server/internal/radio/port"
	"zesdr-server/internal/regs"
)

const (
	// steps is the frequency's steps of the receive rate, kMin and kMax a
	// step's ends (dmx_mixerN_frequency's description).
	steps, kMin, kMax = 1024, -512, 511
	// decimationMin and decimationMax are the decimations' ends, each a
	// power of two (dmx_mixerN_decimation's description).
	decimationMin, decimationMax = 4, 32
	// off is a decimation that switches a downmixer off.
	off = 0
	// stepMask keeps a step's bits, two's complement.
	stepMask = steps - 1
	// rx2 is dmx_mixerN_channel's value of RX2; 0 is RX1.
	rx2 = 1
)

// channelNames are the channels as the replies name them.
var channelNames = map[uint32]string{0: "rx1", rx2: "rx2"}

// mixer is one downmixer's registers and its bit of dmx_apply.
type mixer struct {
	decimation, frequency, channel regs.Register32
	apply                          uint32
}

// mixers returns the downmixers' registers, in order: each its bank of
// dmx_mixer<n>_* and its bit of dmx_apply, bit n downmixer n's (ARCH-056).
// The array's length is the protocol's count; a build of another count of
// banks fails to compile.
func mixers(d *regs.Dmx) [api.DmxDownmixers]mixer {
	var all [api.DmxDownmixers]mixer
	banks := [len(all)]regs.DmxMixer(d.Mixer)
	for n, bank := range banks {
		all[n] = mixer{bank.Decimation, bank.Frequency, bank.Channel, 1 << n}
	}
	return all
}

// Register adds the downmixers' handlers to r, and to p the watcher that
// switches them all off as a lease ends; on a build without the
// downmixers none (ARCH-131).
func Register(r *control.Registry, p *port.Port) {
	// Nothing of a block the build leaves out.
	d := p.Blocks().Dmx
	if d == nil {
		return
	}
	all := mixers(d)
	p.Watch(func(c port.Change) {
		if c == port.ChangeLeaseEnding {
			allOff(d, all)
		}
	})

	// The four, their settings set, one off.
	control.Handle(r, func(*control.Call, *api.ClientMessage_DownmixGet) (*api.Response_DownmixGet, error) {
		return &api.Response_DownmixGet{DownmixGet: state(p, d, all)}, nil
	})
	control.Handle(r, func(_ *control.Call, req *api.ClientMessage_DownmixSet) (*api.Response_DownmixSet, error) {
		if err := set(p, d, all, req.DownmixSet); err != nil {
			return nil, err
		}
		return &api.Response_DownmixSet{DownmixSet: state(p, d, all)}, nil
	})
	control.Handle(r, func(_ *control.Call, req *api.ClientMessage_DownmixOff) (*api.Response_DownmixOff, error) {
		n := req.DownmixOff.GetDownmixer()
		if n >= api.DmxDownmixers {
			return nil, port.Invalid("downmixer %d: 0 to %d", n, api.DmxDownmixers-1)
		}
		all[n].decimation.Write(off)
		d.Apply.Write(all[n].apply)
		return &api.Response_DownmixOff{DownmixOff: state(p, d, all)}, nil
	})
}

// set checks a downmixer's settings and writes them, applied together:
// the downmixer, the channel (in 1R1T the one the chip receives), a
// decimation of a power of two, and a frequency within half the receive
// rate, rounded to a step. Needs init. Returns the reply's error.
func set(p *port.Port, d *regs.Dmx, all [api.DmxDownmixers]mixer, req *api.DownmixSetRequest) error {
	// The downmixer, the channel, the decimation.
	n, dec := req.GetDownmixer(), req.GetDecimation()
	if n >= api.DmxDownmixers {
		return port.Invalid("downmixer %d: 0 to %d", n, api.DmxDownmixers-1)
	}
	channel, ok := map[api.Channel]uint32{api.Channel_CHANNEL_RX1: 0, api.Channel_CHANNEL_RX2: rx2}[req.GetChannel()]
	if !ok {
		return port.Invalid("channel %v: rx1 or rx2", req.GetChannel())
	}
	if dec < decimationMin || dec > decimationMax || dec&(dec-1) != 0 {
		return port.Invalid("a decimation of %d: a power of two, %d to %d", dec, decimationMin, decimationMax)
	}

	// The frequency as a step of the rate, which needs the driver.
	rate, err := p.Chip().SampleRate(chip.RX)
	if err != nil {
		return port.Failure(err)
	}
	if mode, rx, _ := p.Mode(); mode == api.Mode_MODE_1R1T && channel+1 != rx {
		return control.Fail(api.Error_FAILED_PRECONDITION, syscall.EINVAL, "1R1T receives RX%d only", rx)
	}
	k, err := step(req.GetFrequencyHz(), rate)
	if err != nil {
		return err
	}

	// The three, then the downmixer's bit of the commit.
	m := all[n]
	m.channel.Write(channel)
	m.frequency.Write(uint32(k) & stepMask)
	m.decimation.Write(dec)
	d.Apply.Write(m.apply)
	return nil
}

// step returns hz as a step k of rate / steps, rounded to the nearest,
// refused beyond half the rate (kMin to kMax).
func step(hz int64, rate uint32) (int64, error) {
	k := int64(math.Round(float64(hz) * steps / float64(rate)))
	if hz > math.MaxUint32 || hz < -math.MaxUint32 || k < kMin || k > kMax {
		return 0, port.Invalid("%d Hz is beyond half the sample rate (%d Hz)", hz, rate)
	}
	return k, nil
}

// allOff switches every downmixer off, applied together.
func allOff(d *regs.Dmx, all [api.DmxDownmixers]mixer) {
	var bits uint32
	for _, m := range all {
		m.decimation.Write(off)
		bits |= m.apply
	}
	d.Apply.Write(bits)
}

// state returns the four downmixers' settings and the counts; each one's
// frequency and rate in Hz while the driver gives the receive rate.
func state(p *port.Port, d *regs.Dmx, all [api.DmxDownmixers]mixer) *api.DownmixReply {
	rate, err := p.Chip().SampleRate(chip.RX)
	reply := &api.DownmixReply{Slot: regs.SlotDownmix, Frames: d.Frames.Read(), Packets: d.Packets.Read(),
		Dropped: d.Dropped.Read()}
	for n, m := range all {
		// The step, as signed; a decimation of no power of two is off.
		k := int64(m.frequency.Read() & stepMask)
		if k > kMax {
			k -= steps
		}
		dec := m.decimation.Read()
		if dec < decimationMin || dec > decimationMax || dec&(dec-1) != 0 {
			dec = off
		}
		mx := &api.Downmixer{Downmixer: uint32(n), Channel: channelNames[m.channel.Read()&rx2],
			Decimation: dec, K: int32(k)}

		// In Hz, with the driver's rate.
		if err == nil && rate != 0 {
			hz, sps := k*int64(rate)/steps, uint64(0)
			if dec != off {
				sps = uint64(rate) / uint64(dec)
			}
			mx.Frequency, mx.Rate = &hz, &sps
		}
		reply.Downmixers = append(reply.Downmixers, mx)
	}
	return reply
}
