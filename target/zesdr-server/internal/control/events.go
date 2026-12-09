//
// events.go: the events for every client, and a token's warnings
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

// Events for every client (the lease, Changed, Snapshot, the clock's) go
// through each connection's Broadcast, which drops them for a client whose
// queue is full, so that a slow watcher holds nobody (ARCH-114); a
// client's own events go through Send and are never dropped. A token's
// connection is warned 5 minutes and 1 minute before its expiry, and
// closed at it (ARCH-106): control removes it then, a lease it holds ended
// without the grace, and the transport closes the connection.

package control

import (
	"time"

	"zesdr-server/api"
)

// eventMessage returns ev as an event of no request.
func eventMessage(ev *api.Event) *api.ServerMessage {
	return &api.ServerMessage{Message: &api.ServerMessage_Event{Event: ev}}
}

// broadcast sends ev to every client but except (nil for none), with the
// mutex held.
func (c *Control) broadcast(ev *api.Event, except *client) {
	m := eventMessage(ev)
	for _, cl := range c.clients {
		if cl != except {
			cl.conn.Broadcast(m)
		}
	}
}

// credentialEvent sends cl a CredentialEvent of kind about its token's
// expiry, left the time left, with the mutex held.
func (c *Control) credentialEvent(cl *client, kind api.CredentialEvent_Kind, left time.Duration) {
	expires := cl.peer.Credential.Expires
	cl.send(0, &api.Event{Event: &api.Event_Credential{Credential: &api.CredentialEvent{
		Kind: kind, Expires: expires.Unix(), SecondsLeft: uint32(left / time.Second)}}})
}

// warn warns cl, while it is open, that its token expires in ahead, the
// time its timer was set before the expiry: no clock is read again, so a
// clock_reset since changes nothing (ARCH-106).
func (c *Control) warn(cl *client, ahead time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.clients[cl.conn] == cl {
		c.credentialEvent(cl, api.CredentialEvent_EXPIRING, ahead)
	}
}

// expire tells cl, while it is open, that its token has expired, removes
// it at once, a lease it holds ended without the grace, and closes its
// connection with END_EXPIRED.
func (c *Control) expire(cl *client) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.clients[cl.conn] == cl {
		c.credentialEvent(cl, api.CredentialEvent_EXPIRED, 0)
		c.remove(cl, api.ControlEvent_END_EXPIRED)
		cl.conn.Close(api.ControlEvent_END_EXPIRED)
	}
}
