//
// path.go: the shared network path: its settings and its counts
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

// The three MTUs and the two bursts are the board's, not the radio's:
// they outlast a lease (ARCH-108). The bursts are written together and
// applied by net_apply (ARCH-056); an MTU is one word. The counts are the
// gateware's from its reset, wrapping at 2^32; a slot's bytes, which its
// reply carries in 64 bits, are extended across their reads (port.Count).

package net

import (
	"zesdr-server/api"
	"zesdr-server/internal/radio/port"
	"zesdr-server/internal/regs"
)

const (
	// mtuMin is an MTU's smallest value: the IPv4 datagram every host
	// takes (RFC 791).
	mtuMin = 576
	// burstMax is a burst's largest value, its register's width.
	burstMax = 1<<regs.NetBurstBits - 1
	// netApply is net_apply's bit: the bursts written are the bursts.
	netApply = 1
)

// limit is an MTU's register and the build's ceiling for it.
type limit struct {
	reg regs.Register32
	max uint32
}

// limits returns the MTUs' registers by the limit they set.
func limits(b *regs.Blocks) map[api.MtuLimit]limit {
	return map[api.MtuLimit]limit{
		api.MtuLimit_MTU_LIMIT_RX:    {b.Net.Mtu, regs.NetPortPacketMax},
		api.MtuLimit_MTU_LIMIT_LINUX: {b.Net.LinuxMtu, regs.NetLinuxPacketMax},
		api.MtuLimit_MTU_LIMIT_SDR:   {b.Net.SdrMtu, regs.NetSdrPacketMax},
	}
}

// slotBytes is each slot's two counts of bytes, extended to 64 bits.
type slotBytes [regs.SlotCount]struct{ rx, tx port.Count }

// newSlotBytes returns the slots' counts of bytes in b, from the gateware's
// reset.
func newSlotBytes(b *regs.Blocks) *slotBytes {
	var c slotBytes
	for k := range c {
		c[k].rx, c[k].tx = port.NewCount(b.Slot.Member[k].RxBytes), port.NewCount(b.Slot.Member[k].TxBytes)
	}
	return &c
}

// path returns the shared path's settings and counts, and each slot's, its
// bytes from bytes.
func path(b *regs.Blocks, bytes *slotBytes) *api.NetReply {
	// The settings and the shared path's counts.
	n := &b.Net
	reply := &api.NetReply{
		Ip: addressText(n.Ip.Read()), RxMtu: n.Mtu.Read(), LinuxMtu: n.LinuxMtu.Read(), SdrMtu: n.SdrMtu.Read(),
		SdrBurst: n.SdrBurst.Read(), LinuxBurst: n.LinuxBurst.Read(),
		RxErrors: n.RxErrors.Read(), RxFiltered: n.RxFiltered.Read(), RxLocalDropped: n.RxLocalDropped.Read(),
		RxOversize: n.RxOversize.Read(), LinuxRxDropped: n.LinuxRxDropped.Read(),
		LinuxTxDropped: n.LinuxTxDropped.Read(), LinuxTxLocalDropped: n.LinuxTxLocalDropped.Read(),
		LocalToSlots: n.LocalToSlots.Read(),
	}

	// Each slot's.
	for k := range b.Slot.Member {
		s := &b.Slot.Member[k]
		reply.Slots = append(reply.Slots, &api.SlotCounts{
			Slot: uint32(k), RxFrames: s.RxFrames.Read(), RxBytes: bytes[k].rx.Read(),
			RxFiltered: s.RxFiltered.Read(), RxDropped: s.RxDropped.Read(),
			RxChecksum: s.RxChecksum.Read(), TxFrames: s.TxFrames.Read(),
			TxBytes: bytes[k].tx.Read(), TxDropped: s.TxDropped.Read(),
		})
	}
	return reply
}

// setMTU sets the MTU that req's limit names, mtuMin to the build's
// ceiling for it. Returns the reply's error.
func setMTU(b *regs.Blocks, req *api.NetMtuRequest) error {
	l, ok := limits(b)[req.GetLimit()]
	if !ok {
		return port.Invalid("net mtu %v: rx, linux or sdr", req.GetLimit())
	}
	if req.GetBytes() < mtuMin || req.GetBytes() > l.max {
		return port.Invalid("an MTU of %d bytes: %d to %d", req.GetBytes(), mtuMin, l.max)
	}
	l.reg.Write(req.GetBytes())
	return nil
}

// setBursts sets both bursts, 0 to burstMax each, then applies them
// together. Returns the reply's error.
func setBursts(b *regs.Blocks, req *api.NetBurstRequest) error {
	if req.GetSdr() > burstMax || req.GetLinux() > burstMax {
		return port.Invalid("bursts of %d and %d frames: 0 to %d each", req.GetSdr(), req.GetLinux(), burstMax)
	}
	b.Net.SdrBurst.Write(req.GetSdr())
	b.Net.LinuxBurst.Write(req.GetLinux())
	b.Net.Apply.Write(netApply)
	return nil
}
