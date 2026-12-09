//
// server.go: the server's connections, their caps, and the Unix socket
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

// The Server holds every connection of the transports, counts them per address
// (the Unix socket's peers as the board's one address) and per key or token
// against the shared constants' caps (ARCH-114), and serves the board's Unix
// socket, whose peers are logged in by the socket file's group, the kernel's
// check, with the peer's user as their credential (ARCH-103, ARCH-111). Its
// listener alone marks a Peer Local.

package transport

import (
	"crypto/sha256"
	"errors"
	"log/slog"
	"net"
	"net/netip"
	"sync"
	"time"

	"golang.org/x/sys/unix"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"

	"zesdr-server/api"
	"zesdr-server/internal/auth"
	"zesdr-server/internal/config"
	"zesdr-server/internal/control"
)

// credentialKey is what the cap per credential counts by: its kind and
// its fingerprint, token id, Unix user or web password.
type credentialKey struct {
	kind api.Credential
	id   string
}

// Server serves the transports' connections.
type Server struct {
	control     *control.Control
	store       *auth.Store
	certificate [sha256.Size]byte
	version     string
	board       string
	// loginTimeout is the time a connection has to log in: the constant
	// loginTimeout; checkEvery and silentAfter are a connection's timer's
	// period and the silence that closes it: control's HeartbeatInterval
	// and LostAfter. Shorter in a test.
	loginTimeout, checkEvery, silentAfter time.Duration
	// started is when the server was made, the origin of now.
	started time.Time

	mu            sync.Mutex
	closing       bool
	conns         map[*conn]bool
	perAddress    map[netip.Addr]int
	perCredential map[credentialKey]int
	wg            sync.WaitGroup
}

// New returns the transports' server, which hands its logged-in
// connections to c and takes logins by store's keys and tokens.
// certificate is the SHA-256 of the TLS certificate's DER, which a key's
// challenge covers (ARCH-105): cmd passes in what web made. version is the
// server's and board the board's host name, which a logged-in hello gives.
func New(c *control.Control, store *auth.Store, certificate [sha256.Size]byte, version, board string) *Server {
	return &Server{control: c, store: store, certificate: certificate, version: version, board: board,
		loginTimeout: loginTimeout, checkEvery: control.HeartbeatInterval, silentAfter: control.LostAfter,
		started: time.Now(), conns: map[*conn]bool{}, perAddress: map[netip.Addr]int{},
		perCredential: map[credentialKey]int{}}
}

// now returns the nanoseconds since the server was made, on the monotonic
// clock: a step of the wall clock, which the server's own SNTP client makes
// (ARCH-112), moves no connection's silence (ARCH-107).
func (s *Server) now() int64 {
	return int64(time.Since(s.started))
}

// ServeUnix serves the Unix socket's connections until l is closed, then
// returns nil; another error of its accept is returned. A peer whose
// credentials the kernel does not give is closed.
func (s *Server) ServeUnix(l *net.UnixListener) error {
	for {
		// The next peer.
		nc, err := l.AcceptUnix()
		if errors.Is(err, net.ErrClosed) {
			return nil
		}
		if err != nil {
			return err
		}

		// Its user, its credential; logged in by the socket's group.
		uid, err := peerUser(nc)
		if err != nil {
			slog.Warn("transport: a Unix socket's peer without credentials", "error", err)
			nc.Close()
			continue
		}
		peer := control.Peer{ID: s.control.NextPeerID(), Local: true, Credential: auth.UnixCredential(uid)}
		s.start(newFrameLink(nc), "", peer, true)
	}
}

// peerUser returns the user of the Unix socket's peer, as the kernel gives
// it (SO_PEERCRED).
func peerUser(nc *net.UnixConn) (uint32, error) {
	raw, err := nc.SyscallConn()
	if err != nil {
		return 0, err
	}
	var cred *unix.Ucred
	var credErr error
	if err := raw.Control(func(fd uintptr) {
		cred, credErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil {
		return 0, err
	}
	if credErr != nil {
		return 0, credErr
	}
	return cred.Uid, nil
}

// start serves a new connection on l, unless the server is closing or its
// address or, logged in from its start, its credential is over its cap,
// which closes it at once.
func (s *Server) start(l link, subprotocol string, peer control.Peer, loggedIn bool) {
	c := s.reserve(subprotocol, peer, loggedIn)
	if c == nil {
		l.close()
		return
	}
	c.link = l
	if !s.launch(c) {
		l.close()
	}
}

// reserve returns a new connection of peer, its link not yet given,
// counted under its caps (its address's and, logged in from its start,
// its credential's); nil, counting nothing, when the server is closing or
// a cap is over. A reserved connection is launched or released.
func (s *Server) reserve(subprotocol string, peer control.Peer, loggedIn bool) *conn {
	c := newConn(s, nil, subprotocol, peer, loggedIn)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || !s.admit(c, loggedIn) {
		return nil
	}
	return c
}

// launch serves the reserved connection c, its link given, on goroutines
// of its own; false, its place released, when the server has begun to
// close since it was reserved: the caller closes its link.
func (s *Server) launch(c *conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing {
		s.releaseLocked(c)
		return false
	}
	s.conns[c] = true
	s.wg.Add(1)
	go s.serve(c)
	return true
}

// serve runs a connection: its writer, on the WebSocket its ping, control's
// Open or its login's time, its reader, and on this goroutine its
// heartbeat's timer; once it closes, control told at once, then the
// reader, the writer and the ping waited for and its place in the caps
// released.
func (s *Server) serve(c *conn) {
	defer s.wg.Done()
	go c.write()

	// The WebSocket's heartbeat, the server's ping (ARCH-107), and then
	// the end of its closing handshake, which the writer's close begins.
	pinging := make(chan struct{})
	go func() {
		defer close(pinging)
		if ws, ok := c.link.(*webSocketLink); ok {
			ws.ping(c)
			<-ws.closed
		}
	}()

	// Logged in from the start, or given its time to log in.
	if c.isLoggedIn() {
		c.open(func() {})
	} else {
		login := time.AfterFunc(s.loginTimeout, func() {
			if !c.isLoggedIn() {
				c.Close(api.ControlEvent_END_UNSPECIFIED)
				c.link.close()
			}
		})
		defer login.Stop()
	}

	// Its messages, and its timer, until it closes.
	reading := make(chan struct{})
	go func() {
		defer close(reading)
		c.read()
		c.Close(api.ControlEvent_END_UNSPECIFIED)
	}()
	c.watch()

	// Its end.
	c.handBack()
	<-reading
	<-c.written
	<-pinging
	s.release(c)
}

// admit counts c under its caps, with the mutex held: its address, and its
// credential when withCredential; false, counting nothing, when one is
// over.
func (s *Server) admit(c *conn, withCredential bool) bool {
	address, byAddress := addressOf(c.Peer())
	if byAddress && s.perAddress[address] >= config.ConnectionsPerAddress {
		return false
	}
	if withCredential && !s.countCredential(c) {
		return false
	}
	if byAddress {
		s.perAddress[address]++
		c.countedAddress = true
	}
	return true
}

// admitCredential counts c's credential under its cap, once it has logged
// in; false, counting nothing, when it is over.
func (s *Server) admitCredential(c *conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.countCredential(c)
}

// countCredential counts c's credential under its cap, with the mutex
// held, a key's or a token's alone; false, counting nothing, when it is
// over.
func (s *Server) countCredential(c *conn) bool {
	key, counted := credentialOf(c.Peer().Credential)
	if !counted {
		return true
	}
	if s.perCredential[key] >= config.ConnectionsPerCredential {
		return false
	}
	s.perCredential[key]++
	c.countedCredential = true
	return true
}

// release takes c out of the server and of what the caps count.
func (s *Server) release(c *conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.releaseLocked(c)
}

// releaseLocked is release with the mutex held.
func (s *Server) releaseLocked(c *conn) {
	delete(s.conns, c)
	if address, _ := addressOf(c.Peer()); c.countedAddress {
		s.perAddress[address]--
		if s.perAddress[address] == 0 {
			delete(s.perAddress, address)
		}
	}
	if key, _ := credentialOf(c.Peer().Credential); c.countedCredential {
		s.perCredential[key]--
		if s.perCredential[key] == 0 {
			delete(s.perCredential, key)
		}
	}
}

// addressOf returns the address the cap per address counts peer by, and
// whether it counts it: a computer's on the network, or the zero address,
// the board's own, for the Unix socket's peers (ARCH-114).
func addressOf(peer control.Peer) (netip.Addr, bool) {
	if peer.Local {
		return netip.Addr{}, true
	}
	return peer.Remote, peer.Remote.IsValid()
}

// credentialOf returns what the cap per credential counts cred by, and
// whether it counts it: a key and a token alone; the web password and the
// Unix socket's users count per address (ARCH-114).
func credentialOf(cred auth.Credential) (credentialKey, bool) {
	counted := cred.Kind == api.Credential_CREDENTIAL_KEY || cred.Kind == api.Credential_CREDENTIAL_TOKEN
	return credentialKey{kind: cred.Kind, id: cred.ID}, counted
}

// Close closes every connection, END_SERVER_STOPPING, refuses every
// connection after it, and waits until each has ended.
func (s *Server) Close() {
	s.mu.Lock()
	s.closing = true
	for c := range s.conns {
		c.Close(api.ControlEvent_END_SERVER_STOPPING)
	}
	s.mu.Unlock()
	s.wg.Wait()
}

// descriptors returns the serialised FileDescriptorSet of zesdr.proto and
// its dependencies (HelloReply.descriptors, REQ-RAD-012).
var descriptors = sync.OnceValue(func() []byte {
	file := api.File_zesdr_proto
	set := &descriptorpb.FileDescriptorSet{}
	for i := range file.Imports().Len() {
		set.File = append(set.File, protodesc.ToFileDescriptorProto(file.Imports().Get(i).FileDescriptor))
	}
	set.File = append(set.File, protodesc.ToFileDescriptorProto(file))
	data, err := proto.Marshal(set)
	if err != nil {
		panic(err)
	}
	return data
})
