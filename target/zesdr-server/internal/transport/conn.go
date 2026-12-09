//
// conn.go: one connection, its login, its queue and its heartbeat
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

// A connection of any transport (the protocol's page, "Hello and login";
// ARCH-114): its reader serves its messages, hello and login itself, every
// other one through control once it has logged in; its writer empties its
// bounded queue onto the link. Before the login a message is at most 4 KiB
// and the connection is closed after 5 s; after it, at most 16 MiB. A
// reply, or the connection's own event, that finds the queue full closes
// the connection; an event for every client is dropped once the queue is
// half full, so that room stays for the replies and a slow watcher holds
// nobody. Its heartbeat's timer, on serve's goroutine, checks the
// credential again every heartbeat interval (ARCH-104, ARCH-106), a key or
// signer file gone ending the connection, and closes a logged-in connection
// silent for LostAfter. A heartbeat frame costs no lock and no file: it is
// told to control at most twice per heartbeat interval. Once the
// connection closes nothing more of it is served, and control is told at
// once, before what is queued has left.

package transport

import (
	"encoding/hex"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"zesdr-server/api"
	"zesdr-server/internal/auth"
	"zesdr-server/internal/config"
	"zesdr-server/internal/control"
)

// The guards of ARCH-114 (the sizes and the queue's from the shared
// constants, ARCH-098), and the time a closed connection's queue is given
// to leave.
const (
	loginTimeout = 5 * time.Second
	flushTimeout = time.Second
)

// apiVersion is the protocol's version this server speaks: 1, zesdr.v1.
const apiVersion = 1

// errClosed is a message for a connection whose queue could not take it,
// or that is closed.
var errClosed = errors.New("the connection is closed")

// codec turns a connection's messages into bytes and back: Protobuf's
// binary encoding, or on zesdr.v1.json its JSON mapping, which writes the
// fields' names as in the .proto and ignores a field it does not know (the
// protocol's page, "JSON for browsers").
type codec struct {
	marshal   func(proto.Message) ([]byte, error)
	unmarshal func([]byte, proto.Message) error
}

// The two codecs.
var (
	binaryCodec = codec{marshal: proto.Marshal, unmarshal: proto.Unmarshal}
	jsonCodec   = codec{marshal: protojson.MarshalOptions{UseProtoNames: true}.Marshal,
		unmarshal: protojson.UnmarshalOptions{DiscardUnknown: true}.Unmarshal}
)

// conn is one connection of a transport.
type conn struct {
	server *Server
	link   link
	// subprotocol is the WebSocket's agreed one, which a key's login signs
	// (ARCH-105); empty on the Unix socket, which has no login. codec is
	// the encoding it agreed to.
	subprotocol string
	codec       codec
	nonce       [auth.NonceSize]byte
	queue       chan *api.ServerMessage
	closing     chan struct{} // closed by Close: the writer empties the queue and ends
	written     chan struct{} // closed when the writer has ended
	closeOnce   sync.Once

	peer     atomic.Pointer[control.Peer]
	loggedIn atomic.Bool
	// lastFrame is when a frame last came, lastBeat when control was last
	// told a heartbeat, in the server's nanoseconds (Server.now).
	lastFrame, lastBeat atomic.Int64

	// handover is held while the connection is handed to control or taken
	// back: handed, once control has been told that it closed, keeps a
	// login from opening it again.
	handover sync.Mutex
	handed   bool

	mu  sync.Mutex
	end api.ControlEvent_End
	// counted is what the caps count of the connection, under the Server's
	// mutex (Server.admit).
	countedAddress, countedCredential bool
}

// newConn returns a connection on l of peer, logged in from its start or
// not; the writer runs from serve on.
func newConn(s *Server, l link, subprotocol string, peer control.Peer, loggedIn bool) *conn {
	c := &conn{server: s, link: l, subprotocol: subprotocol, codec: binaryCodec, nonce: auth.NewNonce(),
		queue:   make(chan *api.ServerMessage, config.SendQueueMessages),
		closing: make(chan struct{}), written: make(chan struct{})}
	if subprotocol == SubprotocolJSON {
		c.codec = jsonCodec
	}
	c.peer.Store(&peer)
	c.loggedIn.Store(loggedIn)
	c.lastFrame.Store(s.now())
	return c
}

// Peer returns the connection's Peer (control.Conn).
func (c *conn) Peer() control.Peer {
	return *c.peer.Load()
}

// Send queues a reply or the connection's own event; a full queue closes
// the connection at once (control.Conn).
func (c *conn) Send(m *api.ServerMessage) error {
	select {
	case <-c.closing:
		return errClosed
	case c.queue <- m:
		return nil
	default:
		c.Close(api.ControlEvent_END_UNSPECIFIED)
		c.link.close()
		return errClosed
	}
}

// Broadcast queues an event for every client, dropped once the queue is
// half full (control.Conn).
func (c *conn) Broadcast(m *api.ServerMessage) {
	if len(c.queue) >= config.SendQueueMessages/2 {
		return
	}
	select {
	case c.queue <- m:
	default:
	}
}

// Close ends the connection: what is queued is sent, for flushTimeout at
// most, then the link is closed; end is what control is told
// (control.Conn). A second Close does nothing.
func (c *conn) Close(end api.ControlEvent_End) {
	c.closeOnce.Do(func() {
		c.mu.Lock()
		c.end = end
		c.mu.Unlock()
		close(c.closing)
		time.AfterFunc(flushTimeout, c.link.close)
	})
}

// write sends the queue's messages until the connection closes, then what
// is left in it, and closes the link.
func (c *conn) write() {
	defer close(c.written)
	defer c.link.close()
	for {
		select {
		case m := <-c.queue:
			if c.sendMessage(m) != nil {
				return
			}
		case <-c.closing:
			for {
				select {
				case m := <-c.queue:
					if c.sendMessage(m) != nil {
						return
					}
				default:
					return
				}
			}
		}
	}
}

// sendMessage encodes m by the connection's codec and sends it.
func (c *conn) sendMessage(m *api.ServerMessage) error {
	data, err := c.codec.marshal(m)
	if err != nil {
		return err
	}
	return c.link.send(data)
}

// read serves the connection's messages until its link ends: a heartbeat,
// hello, login, and once logged in every other request through control.
// A message too long or that does not decode ends the connection.
func (c *conn) read() {
	for {
		// The next message, by the size the login allows.
		limit := config.LoginMessageSize
		if c.isLoggedIn() {
			limit = config.MessageSize
		}
		data, err := c.link.receive(limit)
		if err != nil {
			return
		}
		c.lastFrame.Store(c.server.now())

		// Nothing more once the connection closes; a heartbeat.
		select {
		case <-c.closing:
			return
		default:
		}
		if data == nil {
			c.beat()
			continue
		}
		m := &api.ClientMessage{}
		if c.codec.unmarshal(data, m) != nil {
			return
		}

		// The session's own, and the rest once logged in.
		switch {
		case m.GetHello() != nil:
			c.hello(m.GetId(), m.GetHello())
		case m.GetLogin() != nil:
			c.login(m.GetId(), m.GetLogin())
		case !c.isLoggedIn():
			c.fail(m.GetId(), control.Fail(api.Error_UNAUTHENTICATED, 0, "log in first"))
		default:
			c.server.control.Dispatch(c, m)
		}
	}
}

// isLoggedIn reports whether the connection has logged in.
func (c *conn) isLoggedIn() bool {
	return c.loggedIn.Load()
}

// beat takes a heartbeat frame: control told of the first, then at most
// twice per heartbeat interval, so that a flood of frames costs neither
// control's mutex nor a file (ARCH-114). lastBeat is 0 until the first.
func (c *conn) beat() {
	now, last := c.server.now(), c.lastBeat.Load()
	if !c.isLoggedIn() || (last != 0 && now-last < int64(control.HeartbeatInterval/2)) || !c.lastBeat.CompareAndSwap(last, now) {
		return
	}
	c.server.control.Heartbeat(c)
}

// watch is the connection's heartbeat's timer, until it closes: every
// checkEvery a logged-in connection silent for silentAfter is closed, and
// its credential is checked again, a refusal ending it with END_REVOKED
// (ARCH-104, ARCH-107).
func (c *conn) watch() {
	ticker := time.NewTicker(c.server.checkEvery)
	defer ticker.Stop()
	for {
		select {
		case <-c.closing:
			return
		case <-ticker.C:
		}
		if !c.isLoggedIn() {
			continue
		}
		if time.Duration(c.server.now()-c.lastFrame.Load()) > c.server.silentAfter {
			c.Close(api.ControlEvent_END_UNSPECIFIED)
			continue
		}
		if err := c.Peer().Credential.Check(); err != nil {
			c.Send(&api.ServerMessage{Message: &api.ServerMessage_Event{Event: &api.Event{Event: &api.Event_Credential{
				Credential: &api.CredentialEvent{Kind: api.CredentialEvent_REVOKED}}}}})
			c.Close(api.ControlEvent_END_REVOKED)
		}
	}
}

// open hands the logged-in connection to control, unless control was told
// already that it closed; then is sent first, under the same hold (a
// login's reply).
func (c *conn) open(then func()) {
	c.handover.Lock()
	defer c.handover.Unlock()
	if c.handed {
		return
	}
	c.loggedIn.Store(true)
	then()
	c.server.control.Open(c)
}

// handBack tells control, once, that the connection closed, with the end
// its Close was given.
func (c *conn) handBack() {
	c.handover.Lock()
	defer c.handover.Unlock()
	c.handed = true
	if c.isLoggedIn() {
		c.mu.Lock()
		end := c.end
		c.mu.Unlock()
		c.server.control.Close(c, end)
	}
}

// reply queues the reply to the request id.
func (c *conn) reply(id uint64, r *api.Response) {
	c.Send(&api.ServerMessage{Id: id, Message: &api.ServerMessage_Response{Response: r}})
}

// fail queues err's Error as the reply to the request id.
func (c *conn) fail(id uint64, err error) {
	c.reply(id, &api.Response{Reply: &api.Response_Error{Error: control.ErrorOf(err)}})
}

// hello answers hello: before the login the version, the credential NONE
// and the nonce; after it the server, the board, the capabilities, the
// credential and the descriptors when asked (ARCH-100, REQ-RAD-012). A
// version the server does not speak is answered UNIMPLEMENTED and the
// connection closed.
func (c *conn) hello(id uint64, req *api.HelloRequest) {
	// The version.
	if req.GetApiVersion() != apiVersion {
		c.fail(id, control.Fail(api.Error_UNIMPLEMENTED, 0, "this server speaks api_version %d (zesdr.v1) alone",
			apiVersion))
		c.Close(api.ControlEvent_END_UNSPECIFIED)
		return
	}

	// Before the login.
	reply := &api.HelloReply{ApiVersion: apiVersion}
	if !c.isLoggedIn() {
		reply.Nonce = c.nonce[:]
		c.reply(id, &api.Response{Reply: &api.Response_Hello{Hello: reply}})
		return
	}

	// After it.
	peer := c.Peer()
	reply.Server, reply.Board = c.server.version, c.server.board
	reply.Capabilities = c.server.control.Capabilities(peer)
	reply.Credential = peer.Credential.Kind
	if req.GetDescriptors() {
		reply.Descriptors = descriptors()
	}
	c.reply(id, &api.Response{Reply: &api.Response_Hello{Hello: reply}})
}

// login takes a key's or a token's login (ARCH-105, ARCH-106), once per
// connection: a refusal, or a credential over its cap, is answered and the
// connection closed; a login taken hands the connection to control. A
// refusal's reason goes to the refusals' log alone: the client, not yet
// known, learns nothing of the board from it (ARCH-100).
func (c *conn) login(id uint64, req *api.LoginRequest) {
	// Once.
	if c.isLoggedIn() {
		c.fail(id, control.Fail(api.Error_FAILED_PRECONDITION, 0, "this connection has logged in already"))
		return
	}

	// The credential.
	var cred auth.Credential
	var err error
	switch {
	case req.GetKey() != nil:
		cred, err = c.server.store.KeyLogin(req.GetKey(), c.nonce, c.server.certificate, c.subprotocol)
	case req.GetToken() != "":
		cred, err = c.server.store.TokenLogin(req.GetToken())
	default:
		err = errors.New("a login without a key or a token")
		c.server.store.LogRefusal("login", err)
	}
	if err != nil {
		c.fail(id, control.Fail(api.Error_UNAUTHENTICATED, 0, "login refused"))
		c.Close(api.ControlEvent_END_UNSPECIFIED)
		return
	}

	// Its cap.
	peer := c.Peer()
	peer.Credential = cred
	c.peer.Store(&peer)
	if !c.server.admitCredential(c) {
		c.fail(id, control.Fail(api.Error_BUSY, 0, "too many connections of this credential"))
		c.Close(api.ControlEvent_END_UNSPECIFIED)
		return
	}

	// Logged in: the reply, then control.
	reply := &api.LoginReply{Credential: cred.Kind, Fingerprint: cred.ID}
	if cred.Kind == api.Credential_CREDENTIAL_TOKEN {
		reply.Fingerprint, reply.Expires = cred.Signer, cred.Expires.Unix()
		reply.TokenId, _ = hex.DecodeString(cred.ID)
	}
	c.open(func() { c.reply(id, &api.Response{Reply: &api.Response_Login{Login: reply}}) })
}
