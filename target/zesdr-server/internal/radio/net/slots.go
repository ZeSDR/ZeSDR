//
// slots.go: a slot's registers: read, bound and switched off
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

// A slot is off while its port is 0; bound to Linux on the board while its
// remote is Linux's end of the on-board link; else bound to a computer on
// the network (REQ-NET-005). Addresses are the registers' numbers, the
// first octet the most significant; a MAC address likewise in 48 bits.

package net

import (
	"fmt"
	"math"
	"net/netip"

	"zesdr-server/api"
	"zesdr-server/internal/regs"
)

const (
	// maxPort is a UDP port's largest number.
	maxPort = math.MaxUint16
	// macBytes is a MAC address's octets.
	macBytes = 6
	// boundOff, boundLinux and boundEthernet are what a slot is for.
	boundOff, boundLinux, boundEthernet = "off", "linux", "ethernet"
)

// Slots returns the eight slots as their registers have them.
func Slots(b *regs.Blocks) []*api.Slot {
	slots := make([]*api.Slot, regs.SlotCount)
	for n := range slots {
		slots[n] = slot(b, n)
	}
	return slots
}

// SlotOn says whether slot n is bound, to Linux or to a computer.
func SlotOn(b *regs.Blocks, n int) bool {
	return b.Slot.Member[n].Port.Read() != 0
}

// slot returns slot n as its registers have it.
func slot(b *regs.Blocks, n int) *api.Slot {
	s := &b.Slot.Member[n]
	port, remote := s.Port.Read(), s.RemoteIp.Read()
	bound := boundEthernet
	switch {
	case port == 0:
		bound = boundOff
	case remote == regs.NetLinuxIp:
		bound = boundLinux
	}
	return &api.Slot{Slot: uint32(n), Bound: bound, Port: port, Remote: addressText(remote),
		RemotePort: s.RemotePort.Read(), RemoteMac: macText(s.RemoteMac.Read())}
}

// bind writes slot n's port and remote, then commits them together.
func bind(b *regs.Blocks, n int, port, remote, remotePort uint32, mac uint64) {
	s := &b.Slot.Member[n]
	s.RemoteIp.Write(remote)
	s.RemotePort.Write(remotePort)
	s.RemoteMac.Write(mac)
	s.Port.Write(port)
	commit(b, n)
}

// off clears slot n's port and remote, then commits them together.
func off(b *regs.Blocks, n int) {
	bind(b, n, 0, 0, 0, 0)
}

// commit writes slot n's bit of slot_apply, a bit a slot, bit n slot n's
// (ARCH-056).
func commit(b *regs.Blocks, n int) {
	b.Slot.Apply.Write(uint32(1) << n)
}

// addressNumber returns a as the registers hold an IPv4 address.
func addressNumber(a netip.Addr) uint32 {
	o := a.As4()
	return uint32(o[0])<<24 | uint32(o[1])<<16 | uint32(o[2])<<8 | uint32(o[3])
}

// Address returns a register's IPv4 address, the first octet the most
// significant.
func Address(v uint32) netip.Addr {
	return netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)})
}

// addressText returns a register's IPv4 address, dotted.
func addressText(v uint32) string {
	return Address(v).String()
}

// LinuxPort returns slot n's port while it is bound to Linux on the
// board, and false while it is not.
func LinuxPort(b *regs.Blocks, n int) (uint16, bool) {
	s := &b.Slot.Member[n]
	port := s.Port.Read()
	if port == 0 || s.RemoteIp.Read() != regs.NetLinuxIp {
		return 0, false
	}
	return uint16(port), true
}

// Payload returns a slot's payload: the SDR's MTU, at most the build's
// ceiling, less the IP and UDP headers; 0 for an MTU that holds no more.
func Payload(b *regs.Blocks) uint32 {
	mtu := min(b.Net.SdrMtu.Read(), regs.NetSdrPacketMax)
	if mtu <= regs.SlotUdpHeaders {
		return 0
	}
	return mtu - regs.SlotUdpHeaders
}

// macText returns a register's MAC address as 02:00:00:00:00:01.
func macText(v uint64) string {
	var o [macBytes]byte
	for i := range o {
		o[i] = byte(v >> (8 * (macBytes - 1 - i)))
	}
	return fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", o[0], o[1], o[2], o[3], o[4], o[5])
}
