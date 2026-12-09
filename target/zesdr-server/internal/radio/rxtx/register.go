//
// register.go: receive's and transmit's requests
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

// The settings: a gain is every channel's of the mode, or one channel's
// when the request names it (REQ-RAD-002); a receive gain is written
// while receive is on, switched on for the write where it is off; with
// transmit off its synthesizer is powered for a setting whose
// calibrations need it, and powered down again after it (REQ-RAD-005).

package rxtx

import (
	"fmt"
	"log/slog"
	"syscall"

	"zesdr-server/api"
	"zesdr-server/internal/control"
	"zesdr-server/internal/radio/chip"
	"zesdr-server/internal/radio/port"
	"zesdr-server/internal/xadc"
)

// Device is the chip's name in info's reply and loopdelay's.
const Device = "AD9361"

// Register adds receive's and transmit's handlers to r, each on p, and
// status's FPGA readings from fpga.
func Register(r *control.Registry, p *port.Port, fpga *xadc.XADC) {
	// The chip's identity, the features the build has, and the data port's
	// limits (ARCH-029, ARCH-131, REQ-RAD-013).
	control.Handle(r, func(*control.Call, *api.ClientMessage_Info) (*api.Response_Info, error) {
		product, revision, err := p.Chip().Identify()
		if err != nil {
			return nil, port.Failure(err)
		}
		clock, rate1, rate2 := p.ClockMaxHz(), p.RateMax(api.Mode_MODE_1R1T), p.RateMax(api.Mode_MODE_2R2T)
		return &api.Response_Info{Info: &api.InfoReply{Device: Device, ProductId: uint32(product),
			Revision: uint32(revision), Features: p.Blocks().Feature.Built(),
			DataClkMaxHz: &clock, RateMax_1R1THz: &rate1, RateMax_2R2THz: &rate2}}, nil
	})

	// The chip's state, and the FPGA's readings beside it, left out where
	// they cannot be read, the failure logged as it starts and as it ends
	// (ARCH-133, REQ-BRD-012).
	var fpgaLog failureLog
	control.Handle(r, func(*control.Call, *api.ClientMessage_Status) (*api.Response_Status, error) {
		status, err := p.Status()
		if err != nil {
			return nil, port.Failure(err)
		}
		status.Fpga, err = fpga.Read()
		fpgaLog.note(err)
		return &api.Response_Status{Status: status}, nil
	})

	// The settings, read and set, each way.
	control.Handle(r, func(_ *control.Call, req *api.ClientMessage_RxGet) (*api.Response_RxGet, error) {
		reply, err := Get(p, chip.RX, req.RxGet.GetSetting())
		return &api.Response_RxGet{RxGet: reply}, err
	})
	control.Handle(r, func(_ *control.Call, req *api.ClientMessage_TxGet) (*api.Response_TxGet, error) {
		reply, err := Get(p, chip.TX, req.TxGet.GetSetting())
		return &api.Response_TxGet{TxGet: reply}, err
	})
	control.Handle(r, func(call *control.Call, req *api.ClientMessage_RxSet) (*api.Response_RxSet, error) {
		reply, err := Set(call.Context(), p, chip.RX, req.RxSet)
		return &api.Response_RxSet{RxSet: reply}, err
	})
	control.Handle(r, func(call *control.Call, req *api.ClientMessage_TxSet) (*api.Response_TxSet, error) {
		reply, err := Set(call.Context(), p, chip.TX, req.TxSet)
		return &api.Response_TxSet{TxSet: reply}, err
	})

	// The state machine forced, the registers read and written.
	control.Handle(r, func(_ *control.Call, req *api.ClientMessage_Ensm) (*api.Response_Ensm, error) {
		reply, err := ensm(p, req.Ensm.GetState())
		return &api.Response_Ensm{Ensm: reply}, err
	})
	control.Handle(r, func(_ *control.Call, req *api.ClientMessage_RegRead) (*api.Response_RegRead, error) {
		reply, err := regRead(p, req.RegRead.GetAddress(), req.RegRead.GetCount())
		return &api.Response_RegRead{RegRead: reply}, err
	})
	control.Handle(r, func(_ *control.Call, req *api.ClientMessage_RegWrite) (*api.Response_RegWrite, error) {
		reply, err := regWrite(p, req.RegWrite.GetAddress(), req.RegWrite.GetValue())
		return &api.Response_RegWrite{RegWrite: reply}, err
	})

	// The directions.
	control.Handle(r, func(*control.Call, *api.ClientMessage_EnableGet) (*api.Response_EnableGet, error) {
		return &api.Response_EnableGet{EnableGet: &api.EnableReply{Enable: uint32(p.Enabled())}}, nil
	})
	control.Handle(r, func(call *control.Call, req *api.ClientMessage_EnableSet) (*api.Response_EnableSet, error) {
		if err := enable(call, p, req.EnableSet.GetWord()); err != nil {
			return nil, err
		}
		return &api.Response_EnableSet{EnableSet: &api.EnableReply{Enable: uint32(p.Enabled())}}, nil
	})
}

// enableWords are enable's words as rfic_enable's.
var enableWords = map[api.EnableWord]port.Enable{
	api.EnableWord_ENABLE_WORD_RX:    port.EnableRx,
	api.EnableWord_ENABLE_WORD_TX:    port.EnableTx,
	api.EnableWord_ENABLE_WORD_BOTH:  port.EnableBoth,
	api.EnableWord_ENABLE_WORD_OFF:   0,
	api.EnableWord_ENABLE_WORD_RESET: port.EnableReset,
}

// enable switches the directions to word. A direction on needs init.
// Returns the reply's error.
func enable(call *control.Call, p *port.Port, word api.EnableWord) error {
	e, ok := enableWords[word]
	if !ok {
		return control.Fail(api.Error_INVALID_ARGUMENT, syscall.EINVAL, "enable %v: rx, tx, both, off or reset", word)
	}
	if e&port.EnableBoth != 0 && !p.Chip().Initialized() {
		return port.Failure(chip.ErrNotInitialized)
	}
	return port.Failure(p.SetEnable(call.Context(), e))
}

// failureLog logs the FPGA's readings' failure once as it starts and once
// as it ends, so that a client that asks status over and over does not
// repeat the line at its rate. It is used on the radio's worker alone.
type failureLog struct {
	failing bool
}

// note takes a reading's outcome, err nil for one that succeeded or found
// no XADC: it logs err where the readings fail after a success, and their
// return where they succeed after a failure.
func (l *failureLog) note(err error) {
	// The failure's start, and its end.
	switch {
	case err != nil && !l.failing:
		slog.Warn("rxtx: the FPGA's readings left out until they read again", "error", err)
	case err == nil && l.failing:
		slog.Info("rxtx: the FPGA's readings read again")
	}
	l.failing = err != nil
}

// Check refuses a setting's value out of its range (RadioSetRequest's),
// or of the wrong kind, with EINVAL.
func Check(d chip.Direction, req *api.RadioSetRequest) error {
	hz, isHz := req.GetValue().(*api.RadioSetRequest_Hz)
	mdb, isGain := req.GetValue().(*api.RadioSetRequest_GainMdb)
	ok := false
	switch req.GetSetting() {
	case api.Setting_SETTING_LO:
		ok = isHz && hz.Hz >= chip.MinLOHz && hz.Hz <= chip.MaxLOHz
	case api.Setting_SETTING_RATE, api.Setting_SETTING_BANDWIDTH:
		ok = isHz && hz.Hz >= 1 && hz.Hz <= maxHz
	case api.Setting_SETTING_GAIN:
		ok = isGain && gainInRange(d, mdb.GainMdb)
	}

	// A channel names a gain's alone (REQ-RAD-002).
	if req.Channel != nil && req.GetSetting() != api.Setting_SETTING_GAIN {
		return fmt.Errorf("a channel names a gain's alone, not %v: %w", req.GetSetting(), syscall.EINVAL)
	}
	if !ok {
		return fmt.Errorf("%v %v out of its range: %w", req.GetSetting(), req.GetValue(), syscall.EINVAL)
	}
	return nil
}
