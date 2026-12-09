//
// register.go: the port's requests: reset, init and tune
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

// Each handler runs on the radio's worker, checks its arguments before it
// touches the radio, and answers its errors through Failure.

package port

import (
	"zesdr-server/api"
	"zesdr-server/internal/control"
)

// Register adds the port's requests to r: reset, init, tune, eye, port
// and the prbs requests.
func (p *Port) Register(r *control.Registry) {
	// The chip back to its power-up state.
	control.Handle(r, func(call *control.Call, _ *api.ClientMessage_Reset_) (*api.Response_Reset_, error) {
		if err := p.Reset(call.Context()); err != nil {
			return nil, Failure(err)
		}
		return &api.Response_Reset_{Reset_: &api.ResetReply{}}, nil
	})

	// The chip set up in full, answered as status: before the chip's
	// first measurement, so without its temperature.
	control.Handle(r, func(call *control.Call, req *api.ClientMessage_Init) (*api.Response_Init, error) {
		in := req.Init
		if err := p.Init(call.Context(), in.GetMode(), in.GetRxChannel(), in.GetTxChannel()); err != nil {
			return nil, Failure(err)
		}
		status, err := p.Status()
		if err != nil {
			return nil, Failure(err)
		}
		return &api.Response_Init{Init: status}, nil
	})

	// The receive delay's eye.
	control.Handle(r, func(call *control.Call, req *api.ClientMessage_Eye) (*api.Response_Eye, error) {
		reply, err := p.Eye(call.Context(), req.Eye.GetWords())
		if err != nil {
			return nil, Failure(err)
		}
		return &api.Response_Eye{Eye: reply}, nil
	})

	// The port's registers and 16 received samples.
	control.Handle(r, func(*control.Call, *api.ClientMessage_Port) (*api.Response_Port, error) {
		return &api.Response_Port{Port: p.PortState()}, nil
	})

	// The PRBS tests: started, sent, read, stopped.
	control.Handle(r, func(call *control.Call, req *api.ClientMessage_PrbsStart) (*api.Response_PrbsStart, error) {
		reply, err := p.Prbs(call.Context(), req.PrbsStart.GetMode(), req.PrbsStart.GetWords())
		if err != nil {
			return nil, Failure(err)
		}
		return &api.Response_PrbsStart{PrbsStart: reply}, nil
	})
	control.Handle(r, func(*control.Call, *api.ClientMessage_PrbsTx) (*api.Response_PrbsTx, error) {
		reply, err := p.PrbsTx()
		if err != nil {
			return nil, Failure(err)
		}
		return &api.Response_PrbsTx{PrbsTx: reply}, nil
	})
	control.Handle(r, func(*control.Call, *api.ClientMessage_PrbsStatus) (*api.Response_PrbsStatus, error) {
		return &api.Response_PrbsStatus{PrbsStatus: prbsCounts(p.ReadTest())}, nil
	})
	control.Handle(r, func(*control.Call, *api.ClientMessage_PrbsStop) (*api.Response_PrbsStop, error) {
		reply, err := p.StopPrbs()
		if err != nil {
			return nil, Failure(err)
		}
		return &api.Response_PrbsStop{PrbsStop: reply}, nil
	})

	// The data port's delays tuned.
	control.Handle(r, func(call *control.Call, req *api.ClientMessage_Tune) (*api.Response_Tune, error) {
		reply, err := p.Tune(call.Context(), req.Tune.GetWords())
		if err != nil {
			return nil, Failure(err)
		}
		return &api.Response_Tune{Tune: reply}, nil
	})
}
