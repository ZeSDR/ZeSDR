//
// status.go: the chip's state, as status and init answer it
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

// One reply for both requests: init answers as status does, with the mode
// it set. The chip's temperature is left out until its first measurement
// after init is due, so init's reply never has it.

package port

import (
	"zesdr-server/api"
)

// ensmOther names a state the table has no name for.
const ensmOther = "other"

// ensmNames are the state machine's states by number (AD9361 Reference
// Manual UG-570, register 0x017).
var ensmNames = map[uint8]string{
	0x0: "sleep_wait", 0x5: "alert", 0x6: "tx", 0x7: "tx_flush",
	0x8: "rx", 0x9: "rx_flush", 0xA: "fdd", 0xB: "fdd_flush",
}

// modeNames are the modes as the replies write them.
var modeNames = map[api.Mode]string{api.Mode_MODE_2R2T: "2r2t", api.Mode_MODE_1R1T: "1r1t"}

// Status reads the chip's state; once it is initialised, the lock's time,
// the mode and, once the chip has measured it since init, its temperature,
// left out before (chip.Temperature): nothing waits for it, so that no
// request holds the radio's worker (ARCH-114). Returns the reply, or a
// register's error.
func (p *Port) Status() (*api.StatusReply, error) {
	// The state flags.
	s, err := p.chip.State()
	if err != nil {
		return nil, err
	}
	name, ok := ensmNames[s.Ensm]
	if !ok {
		name = ensmOther
	}
	reply := &api.StatusReply{
		Ensm: name, EnsmState: uint32(s.Ensm), BbpllLocked: s.BBPLLLocked,
		RxLoLocked: s.RxLOLocked, TxLoLocked: s.TxLOLocked, TxSynthOn: s.TxSynthOn,
		Initialized: p.chip.Initialized(),
	}
	if !reply.Initialized {
		return reply, nil
	}

	// What the driver knows: the lock's time, the mode, the temperature
	// once measured.
	temperature, measured, err := p.chip.Temperature()
	if err != nil {
		return nil, err
	}
	if measured {
		reply.TemperatureMc = &temperature
	}
	lockUs := uint32(p.chip.TxLockTime().Microseconds())
	mode := modeNames[p.mode]
	reply.TxLockUs, reply.Mode = &lockUs, &mode
	if p.mode == api.Mode_MODE_1R1T {
		reply.RxChannel, reply.TxChannel = &p.rx, &p.tx
	}
	return reply, nil
}
