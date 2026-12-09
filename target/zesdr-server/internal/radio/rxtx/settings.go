//
// settings.go: the LOs, rates, bandwidths and gains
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

// A setting is read from the driver and set through it. The transmit
// synthesizer, powered down while transmit is off, is powered for a
// transmit LO (settled at the LO it leaves, its lock then asked for at the
// new one) and for a rate or a bandwidth of either way (locked), whose
// calibrations need it, and powered down again after the setting.

package rxtx

import (
	"context"
	"errors"
	"math"
	"syscall"
	"time"

	"zesdr-server/api"
	"zesdr-server/internal/control"
	"zesdr-server/internal/radio/chip"
	"zesdr-server/internal/radio/port"
)

const (
	// maxHz is a rate's or a bandwidth's largest value, the driver's
	// 32-bit field.
	maxHz = math.MaxUint32
	// mdbPerDB is a dB in thousandths.
	mdbPerDB = 1000
	// rxGainLimit bounds a receive gain here; the driver checks its range
	// at the LO.
	rxGainLimit = 100 * mdbPerDB
	// txGainMin and txGainStep are a transmit gain's range and step: its
	// attenuation, 0 to 89.75 dB in quarter dB.
	txGainMin, txGainStep = -89750, 250
	// gainOn is the time a receive chain takes to start when switched on
	// for a gain's write.
	gainOn = time.Millisecond
)

// settingNames are the settings as the replies name them.
var settingNames = map[api.Setting]string{
	api.Setting_SETTING_LO: "lo", api.Setting_SETTING_RATE: "rate",
	api.Setting_SETTING_BANDWIDTH: "bandwidth", api.Setting_SETTING_GAIN: "gain",
}

// gainInRange says whether mdb is a gain direction d takes here: receive
// in whole dB within rxGainLimit, transmit within its attenuation's range
// in its steps.
func gainInRange(d chip.Direction, mdb int32) bool {
	if d == chip.RX {
		return mdb%mdbPerDB == 0 && mdb >= -rxGainLimit && mdb <= rxGainLimit
	}
	return mdb >= txGainMin && mdb <= 0 && mdb%txGainStep == 0
}

// Get reads setting of direction d. Needs init. Returns the reply, or the
// reply's error.
func Get(p *port.Port, d chip.Direction, setting api.Setting) (*api.RadioReply, error) {
	name, ok := settingNames[setting]
	if !ok {
		return nil, control.Fail(api.Error_INVALID_ARGUMENT, syscall.EINVAL, "setting %v: lo, rate, bandwidth or gain", setting)
	}
	if !p.Chip().Initialized() {
		return nil, port.Failure(chip.ErrNotInitialized)
	}
	reply := &api.RadioReply{Setting: name}
	c := p.Chip()
	var err error
	switch setting {
	case api.Setting_SETTING_LO:
		var hz uint64
		hz, err = c.LO(d)
		reply.LoHz = &hz
	case api.Setting_SETTING_RATE:
		var hz uint32
		hz, err = c.SampleRate(d)
		reply.RateHz = proto64(hz)
	case api.Setting_SETTING_BANDWIDTH:
		var hz uint32
		hz, err = c.Bandwidth(d)
		reply.BandwidthHz = proto64(hz)
	case api.Setting_SETTING_GAIN:
		reply.GainMdb, err = gains(p, d)
	}
	if err != nil {
		return nil, port.Failure(err)
	}
	return reply, nil
}

// gains reads both channels' gains of direction d in mdB: receive's gain,
// transmit's attenuation negated; in 1R1T the one channel's twice.
func gains(p *port.Port, d chip.Direction) ([]int32, error) {
	values := make([]int32, chip.ChannelCount)
	for ch := range p.Channels() {
		if d == chip.RX {
			db, err := p.Chip().RxGain(uint8(ch))
			if err != nil {
				return nil, err
			}
			values[ch] = db * mdbPerDB
		} else {
			mdb, err := p.Chip().TxAttenuation(uint8(ch))
			if err != nil {
				return nil, err
			}
			values[ch] = -int32(mdb)
		}
	}
	if p.Channels() == 1 {
		values[1] = values[0]
	}
	return values, nil
}

// Set sets a setting of direction d, a receive gain written while ctx
// lasts, and answers with what the chip then reports. Needs init. Returns
// the reply, or the reply's error.
func Set(ctx context.Context, p *port.Port, d chip.Direction, req *api.RadioSetRequest) (*api.RadioReply, error) {
	// The value, the driver.
	if err := Check(d, req); err != nil {
		return nil, port.Failure(err)
	}
	if !p.Chip().Initialized() {
		return nil, port.Failure(chip.ErrNotInitialized)
	}

	// A rate within the chip's limits and the build's in init's mode,
	// before anything is written (ARCH-132).
	setting := req.GetSetting()
	if setting == api.Setting_SETTING_RATE {
		mode, _, _ := p.Mode()
		if err := p.CheckRate(uint32(req.GetHz()), mode); err != nil {
			return nil, err
		}
	}

	// A receive LO or a rate moves the scan's bands: it stops.
	if (d == chip.RX && setting == api.Setting_SETTING_LO) || setting == api.Setting_SETTING_RATE {
		p.Notify(port.ChangeRxTuned)
	}

	// The setting, its synthesizer bracketed where transmit is off.
	bracket, err := synthFor(p, d, setting)
	if err == nil {
		err = apply(ctx, p, d, req)
	}
	if err == nil && bracket && setting == api.Setting_SETTING_LO {
		err = p.Chip().TxLock()
	}
	if bracket {
		err = errors.Join(err, p.Chip().PowerTxSynth(chip.SynthDown))
	}
	p.MarkChanged()
	if err != nil {
		return nil, port.Failure(err)
	}
	return Get(p, d, setting)
}

// synthFor powers the transmit synthesizer for a setting that needs it
// while transmit is off: a transmit LO, a rate, a bandwidth. Returns
// whether it did, for the power-down after, and its error.
func synthFor(p *port.Port, d chip.Direction, setting api.Setting) (bool, error) {
	needs := setting == api.Setting_SETTING_RATE || setting == api.Setting_SETTING_BANDWIDTH ||
		(d == chip.TX && setting == api.Setting_SETTING_LO)
	if !needs || p.Enabled()&port.EnableTx != 0 {
		return false, nil
	}
	mode := chip.SynthLocked
	if setting == api.Setting_SETTING_LO {
		mode = chip.SynthPowered
	}
	if err := p.Chip().PowerTxSynth(mode); err != nil {
		return false, err
	}
	return true, nil
}

// apply writes the setting through the driver: a gain on the channels the
// request names, every channel of the mode without one.
func apply(ctx context.Context, p *port.Port, d chip.Direction, req *api.RadioSetRequest) error {
	c := p.Chip()
	switch req.GetSetting() {
	case api.Setting_SETTING_LO:
		return c.SetLO(d, req.GetHz())
	case api.Setting_SETTING_RATE:
		return setRate(c, uint32(req.GetHz()))
	case api.Setting_SETTING_BANDWIDTH:
		return c.SetBandwidth(d, uint32(req.GetHz()))
	}
	channels, err := gainChannels(p, d, req.Channel)
	if err != nil {
		return err
	}
	if d == chip.RX {
		return setRxGain(ctx, p, req.GetGainMdb(), channels)
	}
	for _, ch := range channels {
		if err := c.SetTxAttenuation(ch, uint32(-req.GetGainMdb())); err != nil {
			return err
		}
	}
	return nil
}

// setRate sets the sample rate hz through the driver. A step the driver
// fails is the chip's, answered DEVICE_ERROR with the driver's errno,
// EINVAL among them, and chip.SetSampleRate's reason: the rate refused
// and left as it was, or not set and the rate before restored or not.
// Returns nil, or that failure, or another error as it is.
func setRate(c *chip.Chip, hz uint32) error {
	// The rate, then a driver's errno as the chip's failure.
	err := c.SetSampleRate(hz)
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return err
	}
	return control.Fail(api.Error_DEVICE_ERROR, errno, "%v", err)
}

// setRxGain writes the receive gain mdb on the driver's `channels`, by
// hand. The gain takes only while the chip receives: with receive off, it
// is switched on for the write, and off again after it.
func setRxGain(ctx context.Context, p *port.Port, mdb int32, channels []uint8) error {
	// Receive on, where it is off.
	was := p.Enabled()
	if was&port.EnableRx == 0 {
		if err := p.SetEnable(ctx, was|port.EnableRx); err != nil {
			return err
		}
		time.Sleep(gainOn)
	}

	// The gain, then receive as it was.
	var err error
	for _, ch := range channels {
		if err = p.Chip().SetRxGain(ch, mdb/mdbPerDB); err != nil {
			break
		}
	}
	if was&port.EnableRx == 0 {
		err = errors.Join(err, p.SetEnable(ctx, was))
	}
	return err
}

// gainChannels returns the driver's channels a gain of direction d is
// set on: every channel of the mode without `channel`; with it that one, 1
// or 2 in 2R2T, init's channel of the direction in 1R1T, where the
// driver's one channel is 0 (REQ-RAD-002). Returns an argument's error for
// another.
func gainChannels(p *port.Port, d chip.Direction, channel *uint32) ([]uint8, error) {
	// Every channel of the mode.
	if channel == nil {
		all := make([]uint8, p.Channels())
		for ch := range all {
			all[ch] = uint8(ch)
		}
		return all, nil
	}

	// The one named, as the mode has it.
	mode, rx, tx := p.Mode()
	own := rx
	if d == chip.TX {
		own = tx
	}
	switch {
	case mode == api.Mode_MODE_2R2T && *channel >= 1 && *channel <= chip.ChannelCount:
		return []uint8{uint8(*channel - 1)}, nil
	case mode == api.Mode_MODE_1R1T && *channel == own:
		return []uint8{0}, nil
	}
	return nil, port.Invalid("channel %d: not one of the mode's", *channel)
}

// proto64 returns hz as an optional field of 64 bits.
func proto64(hz uint32) *uint64 {
	v := uint64(hz)
	return &v
}
