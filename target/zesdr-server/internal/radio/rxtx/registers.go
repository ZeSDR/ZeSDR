//
// registers.go: the chip's registers, and its state machine forced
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

// reg reads and writes the AD9361's registers by address, with or
// without the driver (its own SPI descriptor before init); ensm forces
// the state machine through the driver. Both are for diagnosis: a write
// can leave the chip in a state the driver does not know of.

package rxtx

import (
	"zesdr-server/api"
	"zesdr-server/internal/radio/chip"
	"zesdr-server/internal/radio/port"
)

const (
	// regReadMax is the most registers one read returns.
	regReadMax = 256
	// regValueMax is a register's largest value: a byte.
	regValueMax = 0xFF
)

// ensmStates are ensm's targets as the driver's states.
var ensmStates = map[api.EnsmTarget]uint8{
	api.EnsmTarget_ENSM_TARGET_ALERT: chip.EnsmAlert,
	api.EnsmTarget_ENSM_TARGET_FDD:   chip.EnsmFDD,
}

// ensm forces the state machine to target. Needs init. Returns the
// status after it, or the reply's error.
func ensm(p *port.Port, target api.EnsmTarget) (*api.StatusReply, error) {
	state, ok := ensmStates[target]
	if !ok {
		return nil, port.Invalid("ensm %v: alert or fdd", target)
	}
	if err := p.Chip().ForceEnsm(state); err != nil {
		return nil, port.Failure(err)
	}
	status, err := p.Status()
	return status, port.Failure(err)
}

// regRead reads count registers (0: 1) from address upwards, none past
// the last. Returns the reply, or the reply's error.
func regRead(p *port.Port, address, count uint32) (*api.RegReply, error) {
	// The range, both ends.
	if count == 0 {
		count = 1
	}
	if address >= chip.RegisterCount || count > regReadMax || address+count > chip.RegisterCount {
		return nil, port.Invalid("%d registers from 0x%03x: 1 to %d, none past 0x%03x",
			count, address, regReadMax, chip.RegisterCount-1)
	}

	// The registers in turn.
	reply := &api.RegReply{Address: address}
	for a := address; a < address+count; a++ {
		v, err := p.Chip().ReadRegister(uint16(a))
		if err != nil {
			return nil, port.Failure(err)
		}
		reply.Values = append(reply.Values, uint32(v))
	}
	return reply, nil
}

// regWrite writes value into the register at address. Returns the reply,
// or the reply's error.
func regWrite(p *port.Port, address, value uint32) (*api.RegReply, error) {
	if address >= chip.RegisterCount || value > regValueMax {
		return nil, port.Invalid("register 0x%03x, value 0x%x: 0x000 to 0x%03x, 0x00 to 0x%02x",
			address, value, chip.RegisterCount-1, regValueMax)
	}
	if err := p.Chip().WriteRegister(uint16(address), uint8(value)); err != nil {
		return nil, port.Failure(err)
	}
	return &api.RegReply{Address: address, Value: &value}, nil
}
