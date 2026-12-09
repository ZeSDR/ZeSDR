//
// conn.go: the connections and the radio, as control sees them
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

// A connection is handed over once it has logged in, by the transport that
// accepted it;
// control keeps a client for each, with its requests under way, its
// subscription and its token's timers. What control calls
// on a Conn never waits: Send and Broadcast queue, Close starts the end,
// and the transport calls Close of Control once the connection is gone.

package control

import (
	"context"
	"net/netip"

	"zesdr-server/api"
	"zesdr-server/internal/auth"
)

// Peer is a connection as the dispatcher and the handlers see it.
type Peer struct {
	// ID is the connection's number, from 1 at the server's start
	// (NextPeerID).
	ID uint64
	// Local is the board's Unix socket: set by its listener alone
	// (ARCH-103).
	Local bool
	// Remote is the client's address; invalid on the Unix socket.
	Remote netip.Addr
	// Credential is the lease's "same credential", its holder's name and
	// what the caps count.
	Credential auth.Credential
}

// Conn is one logged-in connection; transport implements it.
type Conn interface {
	// Peer returns the connection's Peer, which does not change.
	Peer() Peer
	// Send queues a reply or the connection's own event: never dropped;
	// an error closes the connection.
	Send(m *api.ServerMessage) error
	// Broadcast queues an event for every client: dropped when the queue
	// is full (ARCH-114).
	Broadcast(m *api.ServerMessage)
	// Close ends the connection, telling the client why.
	Close(end api.ControlEvent_End)
}

// Radio is what the lease switches; internal/radio/port implements it.
type Radio interface {
	// PowerUp powers the radio up: at a grant, on the worker, before its
	// reply.
	PowerUp(ctx context.Context) error
	// TransmitOff switches transmit off: at the holder's loss and at every
	// end of a lease held, at once, off the worker, with control's mutex
	// held. It is called after the lease's context is cancelled, under
	// which every request of the holder runs: the radio's one writer of its
	// enable register refuses the write of a call whose context is done,
	// checked under the lock that TransmitOff takes, so that a cancelled
	// handler still running cannot switch transmit on again; that lock is
	// held across no SPI transfer and no sleep (ARCH-107).
	TransmitOff()
	// TransmitLost follows TransmitOff on the worker, once the lost
	// holder's cancelled handler has returned: the radio's packages end
	// what transmits, and its synthesizer goes down (REQ-RAD-005).
	TransmitLost()
	// PowerDown powers the radio down, the chip held in reset: at every
	// end of a lease, on the worker.
	PowerDown()
}

// client is control's record of a logged-in connection. Its maps are
// guarded by Control's mutex.
type client struct {
	conn Conn
	peer Peer
	// calls holds the requests under way by their ids, each with what
	// cancels it, called with Control's mutex held.
	calls map[uint64]func()
	// subscription is the client's, or nil.
	subscription *subscription
	// expiry holds the timers of its token's warnings and end.
	expiry []timer
}

// send sends ev to the client as an event of the request id (0 for none):
// never dropped.
func (c *client) send(id uint64, ev *api.Event) {
	c.conn.Send(&api.ServerMessage{Id: id, Message: &api.ServerMessage_Event{Event: ev}})
}

// reply sends the reply to the request id.
func (c *client) reply(id uint64, r *api.Response) {
	c.conn.Send(&api.ServerMessage{Id: id, Message: &api.ServerMessage_Response{Response: r}})
}

// fail answers the request id with err's Error.
func (c *client) fail(id uint64, err error) {
	c.reply(id, &api.Response{Reply: &api.Response_Error{Error: ErrorOf(err)}})
}
