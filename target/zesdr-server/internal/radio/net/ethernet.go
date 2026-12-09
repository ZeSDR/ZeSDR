//
// ethernet.go: a slot sent to a computer on the network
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

// The slot sends from the board's own address, Linux's on eth0 (its DHCP
// lease) unless the request names one, to its remote: an address and a MAC
// address the request gives, or, with to_client, the client's own
// computer, its address as the connection sees it and its MAC address
// from the board's neighbour table (behind a router, the default
// gateway's). The on-board link's two ends are no computer on the network.

package net

import (
	"bufio"
	"io"
	stdnet "net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"syscall"

	"zesdr-server/api"
	"zesdr-server/internal/control"
	"zesdr-server/internal/radio/port"
	"zesdr-server/internal/regs"
)

const (
	// boardInterface is the board's interface on the network, whose
	// address a slot sends from by default.
	boardInterface = "eth0"
	// arpTable and routeTable are the kernel's neighbour and IPv4 route
	// tables, in the board's network namespace, which the server's
	// container shares (ARCH-111).
	arpTable, routeTable = "/proc/net/arp", "/proc/net/route"
	// arpComplete is an ARP entry's flag of a resolved address.
	arpComplete = 0x2
	// routeGateway is a route's flag of a gateway.
	routeGateway = 0x2
)

// ethernet binds the request's slot to a computer on the network, and
// answers with the slot as it then stands and the board's address.
func ethernet(call *control.Call, b *regs.Blocks, req *api.SlotEthernetRequest) (*api.Slot, error) {
	// The slot and its ports.
	n := req.GetSlot()
	if err := checkSlot(n); err != nil {
		return nil, err
	}
	if err := checkUser(b, n); err != nil {
		return nil, err
	}
	if err := checkPort(req.GetPort()); err != nil {
		return nil, err
	}
	if err := checkPort(req.GetRemotePort()); err != nil {
		return nil, err
	}

	// The remote: given, or the client's own computer.
	remote, mac, err := remoteOf(call.Peer(), req)
	if err != nil {
		return nil, err
	}
	if remote == netip.AddrFrom4([4]byte{}) || addressNumber(remote) == regs.NetLinuxIp ||
		addressNumber(remote) == regs.NetSdrIp {
		return nil, control.Fail(api.Error_INVALID_ARGUMENT, syscall.EINVAL,
			"%v is no computer on the network (for Linux on the board: slot %d linux PORT)", remote, n)
	}

	// The board's own address, then the slot with its commit.
	board, err := boardAddress(req)
	if err != nil {
		return nil, err
	}
	b.Net.Ip.Write(addressNumber(board))
	bind(b, int(n), req.GetPort(), addressNumber(remote), req.GetRemotePort(), mac)
	reply := slot(b, int(n))
	text := board.String()
	reply.Board = &text
	return reply, nil
}

// remoteOf returns the remote's address and MAC address: the request's,
// or with to_client the client's, refused on the Unix socket.
func remoteOf(peer control.Peer, req *api.SlotEthernetRequest) (netip.Addr, uint64, error) {
	// The client's own computer.
	if req.GetToClient() {
		if req.GetRemote() != "" || req.GetRemoteMac() != "" {
			return netip.Addr{}, 0, port.Invalid("to_client names its remote itself: no remote or remote_mac")
		}
		remote := peer.Remote.Unmap()
		if peer.Local || !remote.Is4() || !remote.IsGlobalUnicast() {
			return netip.Addr{}, 0, port.Invalid("to_client needs a client on the network over IPv4, not %v", remote)
		}
		mac, err := clientMAC(remote)
		return remote, mac, err
	}

	// The request's.
	remote, err := netip.ParseAddr(req.GetRemote())
	if err != nil || !remote.Is4() {
		return netip.Addr{}, 0, port.Invalid("the remote's address %q: an IPv4 address", req.GetRemote())
	}
	hw, err := stdnet.ParseMAC(req.GetRemoteMac())
	if err != nil || len(hw) != macBytes {
		return netip.Addr{}, 0, port.Invalid("the remote's MAC address %q: 02:00:00:00:00:01", req.GetRemoteMac())
	}
	return remote, macNumber(hw), nil
}

// boardAddress returns the board's address the slot sends from: the
// request's, else Linux's on boardInterface.
func boardAddress(req *api.SlotEthernetRequest) (netip.Addr, error) {
	// The request's.
	if req.Board != nil {
		a, err := netip.ParseAddr(req.GetBoard())
		if err != nil || !a.Is4() {
			return netip.Addr{}, port.Invalid("the board's address %q: an IPv4 address", req.GetBoard())
		}
		return a, nil
	}

	// Linux's, its DHCP lease.
	iface, err := stdnet.InterfaceByName(boardInterface)
	if err == nil {
		addresses, _ := iface.Addrs()
		for _, a := range addresses {
			if p, ok := a.(*stdnet.IPNet); ok && p.IP.To4() != nil {
				return netip.AddrFrom4([4]byte(p.IP.To4())), nil
			}
		}
	}
	return netip.Addr{}, control.Fail(api.Error_FAILED_PRECONDITION, syscall.EADDRNOTAVAIL,
		"the board has no address on %s yet (no DHCP lease): give it with board ADDRESS", boardInterface)
}

// clientMAC returns the MAC address the board reaches the client at: the
// client's own from the neighbour table, else, behind a router, the
// default gateway's.
func clientMAC(client netip.Addr) (uint64, error) {
	if mac, ok := lookUp(arpTable, client); ok {
		return mac, nil
	}
	if gw, ok := readTable(routeTable, defaultGateway); ok {
		if mac, ok := lookUp(arpTable, gw); ok {
			return mac, nil
		}
	}
	return 0, control.Fail(api.Error_FAILED_PRECONDITION, syscall.EHOSTUNREACH,
		"the board has no MAC address for %v or its gateway in its neighbour table", client)
}

// lookUp returns a's MAC address in the neighbour table at path.
func lookUp(path string, a netip.Addr) (uint64, bool) {
	return readTable(path, func(r io.Reader) (uint64, bool) { return neighbour(r, a) })
}

// readTable opens the kernel's table at path and parses it with parse;
// false where it cannot be read.
func readTable[T any](path string, parse func(io.Reader) (T, bool)) (T, bool) {
	f, err := os.Open(path)
	if err != nil {
		var zero T
		return zero, false
	}
	defer f.Close()
	return parse(f)
}

// neighbour returns a's MAC address from a neighbour table in
// /proc/net/arp's form: a header line, then per entry its address, its
// hardware type, its flags, its MAC address, its mask and its device. Only
// a resolved entry counts.
func neighbour(r io.Reader, a netip.Addr) (uint64, bool) {
	lines := bufio.NewScanner(r)
	lines.Scan() // the header
	for lines.Scan() {
		f := strings.Fields(lines.Text())
		if len(f) < 4 || f[0] != a.String() {
			continue
		}
		flags, err := strconv.ParseUint(f[2], 0, 32)
		hw, perr := stdnet.ParseMAC(f[3])
		if err == nil && perr == nil && flags&arpComplete != 0 && len(hw) == macBytes {
			return macNumber(hw), true
		}
	}
	return 0, false
}

// defaultGateway returns boardInterface's default route's gateway from a
// route table in /proc/net/route's form: a header line, then per route its
// device, its destination, its gateway and its flags, the addresses as hex
// of their bytes in the kernel's order (the first octet the least
// significant).
func defaultGateway(r io.Reader) (netip.Addr, bool) {
	lines := bufio.NewScanner(r)
	lines.Scan() // the header
	for lines.Scan() {
		f := strings.Fields(lines.Text())
		if len(f) < 4 || f[0] != boardInterface || f[1] != "00000000" {
			continue
		}
		gw, err := strconv.ParseUint(f[2], 16, 32)
		flags, ferr := strconv.ParseUint(f[3], 16, 32)
		if err == nil && ferr == nil && flags&routeGateway != 0 {
			return netip.AddrFrom4([4]byte{byte(gw), byte(gw >> 8), byte(gw >> 16), byte(gw >> 24)}), true
		}
	}
	return netip.Addr{}, false
}

// macNumber returns a 6-octet MAC address as the registers hold it.
func macNumber(hw stdnet.HardwareAddr) uint64 {
	var v uint64
	for _, o := range hw {
		v = v<<8 | uint64(o)
	}
	return v
}
