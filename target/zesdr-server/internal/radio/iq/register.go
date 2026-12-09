//
// register.go: the IQ stream's requests and its watcher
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

// Each handler checks its words before it writes a register; a stream
// request answers with the stream as it stands after it.

package iq

import (
	"zesdr-server/api"
	"zesdr-server/internal/control"
	"zesdr-server/internal/radio/port"
)

// Register adds the IQ stream's handlers to r, and to p the watcher that
// switches its transmit off at a holder's loss and the stream at a lease's
// end; on a build without the IQ stream none (ARCH-131).
func Register(r *control.Registry, p *port.Port) {
	// Nothing of a block the build leaves out.
	if p.Blocks().Iq == nil {
		return
	}
	s := &stream{p: p, regs: p.Blocks().Iq}
	p.Watch(func(c port.Change) {
		switch c {
		case port.ChangeTransmitOff:
			s.txOff()
		case port.ChangeLeaseEnding:
			s.quiet()
		}
	})

	// The stream's settings and counts, and its four settings.
	control.Handle(r, func(*control.Call, *api.ClientMessage_StreamGet) (*api.Response_StreamGet, error) {
		return &api.Response_StreamGet{StreamGet: s.state()}, nil
	})
	control.Handle(r, func(call *control.Call, req *api.ClientMessage_StreamRx) (*api.Response_StreamRx, error) {
		if err := s.setRx(call.Context(), req.StreamRx.GetChannels(), req.StreamRx.GetSets()); err != nil {
			return nil, port.Failure(err)
		}
		return &api.Response_StreamRx{StreamRx: s.state()}, nil
	})
	control.Handle(r, func(call *control.Call, req *api.ClientMessage_StreamTx) (*api.Response_StreamTx, error) {
		if err := s.setTx(call.Context(), req.StreamTx.GetOn()); err != nil {
			return nil, port.Failure(err)
		}
		return &api.Response_StreamTx{StreamTx: s.state()}, nil
	})
	control.Handle(r, func(_ *control.Call, req *api.ClientMessage_StreamIdle) (*api.Response_StreamIdle, error) {
		if err := s.setIdle(req.StreamIdle.GetMs()); err != nil {
			return nil, err
		}
		return &api.Response_StreamIdle{StreamIdle: s.state()}, nil
	})
	control.Handle(r, func(_ *control.Call, req *api.ClientMessage_StreamDuplex) (*api.Response_StreamDuplex, error) {
		s.setDuplex(req.StreamDuplex.GetOn())
		return &api.Response_StreamDuplex{StreamDuplex: s.state()}, nil
	})

	// The WAV runs: sent, received, both.
	control.Handle(r, func(call *control.Call, req *api.ClientMessage_WavTx) (*api.Response_WavTx, error) {
		w := req.WavTx
		reply, err := s.transfer(call, w.GetFile(), w.GetChannels(), false, 0, 0, w.GetAt(), w.SettleUs, 0)
		return &api.Response_WavTx{WavTx: reply}, err
	})
	control.Handle(r, func(call *control.Call, req *api.ClientMessage_WavRx) (*api.Response_WavRx, error) {
		w := req.WavRx
		reply, err := s.transfer(call, nil, 0, true, w.GetChannels(), int(w.GetSets()), 0, w.SettleUs, w.GetRateHz())
		return &api.Response_WavRx{WavRx: reply}, err
	})
	control.Handle(r, func(call *control.Call, req *api.ClientMessage_WavDuplex) (*api.Response_WavDuplex, error) {
		w := req.WavDuplex
		reply, err := s.transfer(call, w.GetTxFile(), w.GetTxChannels(), true, w.GetRxChannels(), 0, w.GetAt(),
			w.SettleUs, w.GetRateHz())
		return &api.Response_WavDuplex{WavDuplex: reply}, err
	})
}
