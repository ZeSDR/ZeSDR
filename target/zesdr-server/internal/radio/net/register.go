//
// register.go: the slots' requests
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

// Each handler checks its words before it writes a register; a slot's
// settings are written and then committed together by its bit of
// slot_apply (ARCH-056), so that its record changes in one clock
// (ARCH-072).

package net

import (
	"syscall"

	"zesdr-server/api"
	"zesdr-server/internal/control"
	"zesdr-server/internal/radio/port"
	"zesdr-server/internal/regs"
)

// Register adds the slots' handlers to r, and to p the watcher that
// switches every slot off at a lease's end (ARCH-108).
func Register(r *control.Registry, p *port.Port) {
	s := p.Blocks()
	bytes := newSlotBytes(s)
	p.Watch(func(c port.Change) {
		if c == port.ChangeLeaseEnd {
			for n := range regs.SlotCount {
				off(s, n)
			}
		}
	})

	// The eight slots, as their registers have them.
	control.Handle(r, func(*control.Call, *api.ClientMessage_SlotGet) (*api.Response_SlotGet, error) {
		return &api.Response_SlotGet{SlotGet: &api.SlotsReply{Slots: Slots(s)}}, nil
	})

	// A slot for Linux on the board.
	control.Handle(r, func(_ *control.Call, req *api.ClientMessage_SlotLinux) (*api.Response_SlotLinux, error) {
		n, port := req.SlotLinux.GetSlot(), req.SlotLinux.GetPort()
		if err := checkSlot(n); err != nil {
			return nil, err
		}
		if err := checkUser(s, n); err != nil {
			return nil, err
		}
		if err := checkPort(port); err != nil {
			return nil, err
		}
		bind(s, int(n), port, regs.NetLinuxIp, port, 0)
		return &api.Response_SlotLinux{SlotLinux: slot(s, int(n))}, nil
	})

	// A slot to a computer on the network, or to the client's own.
	control.Handle(r, func(call *control.Call, req *api.ClientMessage_SlotEthernet) (*api.Response_SlotEthernet, error) {
		reply, err := ethernet(call, s, req.SlotEthernet)
		return &api.Response_SlotEthernet{SlotEthernet: reply}, err
	})

	// The shared path: its settings and counts, an MTU, the bursts.
	control.Handle(r, func(*control.Call, *api.ClientMessage_NetGet) (*api.Response_NetGet, error) {
		return &api.Response_NetGet{NetGet: path(s, bytes)}, nil
	})
	control.Handle(r, func(_ *control.Call, req *api.ClientMessage_NetMtu) (*api.Response_NetMtu, error) {
		if err := setMTU(s, req.NetMtu); err != nil {
			return nil, err
		}
		return &api.Response_NetMtu{NetMtu: path(s, bytes)}, nil
	})
	control.Handle(r, func(_ *control.Call, req *api.ClientMessage_NetBurst) (*api.Response_NetBurst, error) {
		if err := setBursts(s, req.NetBurst); err != nil {
			return nil, err
		}
		return &api.Response_NetBurst{NetBurst: path(s, bytes)}, nil
	})

	// A slot switched off.
	control.Handle(r, func(_ *control.Call, req *api.ClientMessage_SlotOff) (*api.Response_SlotOff, error) {
		n := req.SlotOff.GetSlot()
		if err := checkSlot(n); err != nil {
			return nil, err
		}
		off(s, int(n))
		return &api.Response_SlotOff{SlotOff: slot(s, int(n))}, nil
	})
}

// checkSlot refuses a slot's number that the build does not have.
func checkSlot(n uint32) error {
	if n >= regs.SlotCount {
		return control.Fail(api.Error_INVALID_ARGUMENT, syscall.EINVAL, "slot %d: 0 to %d", n, regs.SlotCount-1)
	}
	return nil
}

// checkUser refuses to bind slot n where the build leaves its user out: the
// gateware keeps such a slot off whatever is committed (ARCH-131).
func checkUser(b *regs.Blocks, n uint32) error {
	if !b.Feature.SlotBuilt(int(n)) {
		return control.Fail(api.Error_UNIMPLEMENTED, 0,
			"slot %d's user is not built: this build leaves it out", n)
	}
	return nil
}

// checkPort refuses a UDP port of 0 or above 65535.
func checkPort(port uint32) error {
	if port < 1 || port > maxPort {
		return control.Fail(api.Error_INVALID_ARGUMENT, syscall.EINVAL, "UDP port %d: 1 to %d", port, maxPort)
	}
	return nil
}
