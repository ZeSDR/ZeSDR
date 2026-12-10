//
// caps.go: the web's connections counted per address and in all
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

// The web's connections are capped (ARCH-114): one count per remote
// address and one in all, shared by every HTTPS and port 80 listener, a
// WebSocket counted as the connection it was taken on until it closes. A
// connection over either cap is closed as it is accepted, before its TLS
// handshake, so that no host on the network can take the descriptors and
// the processor time that the radio's own files and clients need. The
// refusals are logged through auth's bounded log of refusals.

package web

import (
	"fmt"
	"net"
	"net/netip"
	"sync"
)

// The caps of the web's open connections, from one address and in all
// (ARCH-114).
const (
	connectionsPerAddress = 16
	connectionsInAll      = 64
)

// connectionCaps counts the web's open connections.
type connectionCaps struct {
	mu         sync.Mutex
	perAddress map[netip.Addr]int
	all        int
	// refused is told each connection closed over a cap.
	refused func(error)
}

// newConnectionCaps returns the counts of no connection; refused is told
// each refusal.
func newConnectionCaps(refused func(error)) *connectionCaps {
	return &connectionCaps{perAddress: map[netip.Addr]int{}, refused: refused}
}

// take counts a connection of address, unless that is over a cap: false
// then, counting nothing.
func (c *connectionCaps) take(address netip.Addr) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.all >= connectionsInAll || c.perAddress[address] >= connectionsPerAddress {
		return false
	}
	c.all++
	c.perAddress[address]++
	return true
}

// give counts a connection of address closed.
func (c *connectionCaps) give(address netip.Addr) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.all--
	if c.perAddress[address]--; c.perAddress[address] == 0 {
		delete(c.perAddress, address)
	}
}

// listen returns l, its connections counted under the caps.
func (c *connectionCaps) listen(l net.Listener) net.Listener {
	return &cappedListener{Listener: l, caps: c}
}

// cappedListener is a listener whose connections are counted.
type cappedListener struct {
	net.Listener
	caps *connectionCaps
}

// Accept returns the next connection that fits under the caps, counted
// until it is closed; one over a cap is closed and the next waited for.
func (l *cappedListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		remote, _ := netip.ParseAddrPort(conn.RemoteAddr().String())
		address := remote.Addr().Unmap()
		if l.caps.take(address) {
			return &countedConn{Conn: conn, caps: l.caps, address: address}, nil
		}
		conn.Close()
		l.caps.refused(fmt.Errorf("a connection from %v over the web's caps", address))
	}
}

// countedConn is a connection counted under the caps until it closes.
type countedConn struct {
	net.Conn
	caps    *connectionCaps
	address netip.Addr
	once    sync.Once
}

// Close closes the connection and gives its place back, once.
func (c *countedConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() { c.caps.give(c.address) })
	return err
}
