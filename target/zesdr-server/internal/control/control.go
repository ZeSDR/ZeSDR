//
// control.go: Control, its connections and its stop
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

// Control is the server's one controller of the radio: it holds the
// connections that have logged in, the lease, the worker and the
// subscriptions, all under one mutex. Its timers (the holder's heartbeat,
// the grace, a token's expiry, the subscriptions' ticks) run on a clock
// that a test replaces with one of its own. Nothing it calls under the
// mutex waits: a Conn queues, the worker's submit queues, and the radio's
// TransmitOff takes only the enable lock, which no handler holds while it
// calls into control.

package control

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/protobuf/reflect/protoreflect"

	"zesdr-server/api"
	"zesdr-server/internal/auth"
	"zesdr-server/internal/config"
)

var (
	// ErrLeaseEnded is the cause of a holder's request cancelled by its
	// lease's end, after which the radio is powered down (ARCH-108).
	ErrLeaseEnded = errors.New("the lease ended")
	// ErrStopped is the cause of a request cancelled by the server's stop.
	ErrStopped = errors.New("the server is stopping")
)

// Ending says whether ctx, a request's, was cancelled by its lease's end or
// by the server's stop, after either of which the radio is powered down
// (ARCH-108, ARCH-117); a client's own cancel and a lease's loss are not.
func Ending(ctx context.Context) bool {
	cause := context.Cause(ctx)
	return errors.Is(cause, ErrLeaseEnded) || errors.Is(cause, ErrStopped)
}

// The lease's timings (ARCH-107): the heartbeat's and the loss's, which
// the clients follow too, from the shared constants (ARCH-098).
const (
	// HeartbeatInterval is the period of the heartbeat on every transport.
	HeartbeatInterval = config.HeartbeatIntervalMs * time.Millisecond
	// LostAfter is the silence after which the holder is lost.
	LostAfter = config.HolderLostMs * time.Millisecond
	// GracePeriod is the time in which the holder's credential resumes a
	// lost lease.
	GracePeriod = 30 * time.Second
)

// expiryWarnings are the times before a token's expiry at which its
// connection is warned.
var expiryWarnings = []time.Duration{5 * time.Minute, time.Minute}

// timer is a pending call of a clock, which Stop cancels.
type timer interface {
	// Stop cancels the call; it returns false when the call ran or was
	// stopped already.
	Stop() bool
}

// clock is the time Control's timers run on: the system's, or a test's.
type clock interface {
	// Now returns the current time, which the lease's timings are
	// measured from.
	Now() time.Time
	// Synchronised returns the synchronised time, which a token's expiry
	// is judged by (ARCH-106).
	Synchronised() time.Time
	// AfterFunc calls f on a goroutine of its own once d has passed.
	AfterFunc(d time.Duration, f func()) timer
}

// systemClock is the system's time, and tokens' the synchronised time.
type systemClock struct {
	tokens auth.Clock
}

// Now returns time.Now().
func (systemClock) Now() time.Time {
	return time.Now()
}

// Synchronised returns the tokens' clock's time: the last synchronised
// instant carried on by the monotonic clock, as auth judges a token's
// login by, whatever the system clock reads.
func (s systemClock) Synchronised() time.Time {
	now, _ := s.tokens.Now()
	return now
}

// AfterFunc is time.AfterFunc.
func (systemClock) AfterFunc(d time.Duration, f func()) timer {
	return time.AfterFunc(d, f)
}

// Control is the lease, the dispatcher, the worker and the events.
type Control struct {
	radio    Radio
	registry *Registry
	clock    clock
	work     *worker
	peers    atomic.Uint64

	// ctx is the server's life: every request's context derives from it,
	// and Stop cancels it.
	ctx  context.Context
	stop context.CancelFunc

	mu       sync.Mutex
	clients  map[Conn]*client
	lease    lease
	reads    map[protoreflect.Name]*api.Response // the subscribed reads, as last read
	refresh  timer                               // the subscribed reads' next refresh; nil when none
	stopping bool

	// besides counts the requests running beside the worker, which Stop
	// waits for.
	besides sync.WaitGroup
}

// New returns the server's one Control, which switches radio and serves
// the handlers of registry, and times a token's warnings and end by the
// synchronised time of tokens, the clock auth judges them by; its worker
// runs until Stop.
func New(radio Radio, registry *Registry, tokens auth.Clock) *Control {
	return newControl(radio, registry, systemClock{tokens: tokens})
}

// newControl is New with the clock the timers run on.
func newControl(radio Radio, registry *Registry, clk clock) *Control {
	ctx, stop := context.WithCancelCause(context.Background())
	return &Control{
		radio: radio, registry: registry, clock: clk, work: newWorker(),
		ctx: ctx, stop: func() { stop(ErrStopped) },
		clients: map[Conn]*client{}, reads: map[protoreflect.Name]*api.Response{},
	}
}

// NextPeerID returns the number of a new connection, for its Peer: one
// count for every transport, from 1 at the server's start.
func (c *Control) NextPeerID() uint64 {
	return c.peers.Add(1)
}

// Open adds a connection that has logged in: it is told the lease as it
// stands, and a token's warnings and end are timed (ARCH-106). After Stop
// the connection is closed instead.
func (c *Control) Open(conn Conn) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// None after the stop.
	if c.stopping {
		conn.Close(api.ControlEvent_END_SERVER_STOPPING)
		return
	}

	// The client, told the lease.
	cl := &client{conn: conn, peer: conn.Peer(), calls: map[uint64]func(){}}
	c.clients[conn] = cl
	cl.conn.Broadcast(eventMessage(c.leaseEvent()))

	// Its token's warnings and its end, by the synchronised time.
	expires := cl.peer.Credential.Expires
	if expires.IsZero() {
		return
	}
	now := c.clock.Synchronised()
	for _, ahead := range expiryWarnings {
		if at := expires.Add(-ahead); at.After(now) {
			cl.expiry = append(cl.expiry, c.clock.AfterFunc(at.Sub(now), func() { c.warn(cl, ahead) }))
		}
	}
	cl.expiry = append(cl.expiry, c.clock.AfterFunc(max(expires.Sub(now), 0), func() { c.expire(cl) }))
}

// Heartbeat records a sign of life of conn: a pong or the Unix socket's
// empty frame. It keeps the holder's lease (ARCH-107).
func (c *Control) Heartbeat(conn Conn) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cl := c.clients[conn]; cl != nil && c.lease.state == leaseHeld && c.lease.owner == cl {
		c.lease.beat.Stop()
		c.armBeat(cl)
	}
}

// Close removes conn: its requests are cancelled, its wait for the lease
// ends, and a lease it holds is lost, with the grace, for a plain close
// (END_UNSPECIFIED), or ends at once, without it, for a credential gone
// (END_EXPIRED, END_REVOKED).
func (c *Control) Close(conn Conn, end api.ControlEvent_End) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cl := c.clients[conn]; cl != nil {
		c.remove(cl, end)
	}
}

// remove takes cl out, with the mutex held, as Close says.
func (c *Control) remove(cl *client, end api.ControlEvent_End) {
	delete(c.clients, cl.conn)

	// Its timers, its subscription and its requests.
	for _, t := range cl.expiry {
		t.Stop()
	}
	c.unsubscribe(cl)
	for _, cancel := range cl.calls {
		cancel()
	}

	// The lease it asked for, held or lost.
	l := &c.lease
	switch {
	case l.state == leaseGranting && l.owner == cl:
		l.owner = nil
	case l.state == leaseHeld && l.owner == cl && (end == api.ControlEvent_END_EXPIRED || end == api.ControlEvent_END_REVOKED):
		c.endLease(end, nil, nil)
	case l.state == leaseHeld && l.owner == cl:
		c.loseLease(nil)
	case l.lost == cl:
		l.lost = nil
	}
}

// Event sends e to every client, dropped for a client whose queue is full:
// the clock's ClockEvent.
func (c *Control) Event(e *api.Event) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.broadcast(e, nil)
}

// Stop ends the server's control: no connection is taken, a lease held ends as
// a release does (END_SERVER_STOPPING), every request is cancelled, the worker
// and the requests beside it finish, and every connection is closed. It
// returns once the radio is powered down.
func (c *Control) Stop() {
	// The lease ended and the requests cancelled.
	c.mu.Lock()
	c.stopping = true
	l := &c.lease
	for _, w := range l.queue {
		delete(w.client.calls, w.id)
		w.client.fail(w.id, Fail(api.Error_CANCELLED, 0, "the server is stopping"))
	}
	l.queue = nil
	switch l.state {
	case leaseHeld:
		c.endLease(api.ControlEvent_END_SERVER_STOPPING, l.owner, nil)
	case leaseGrace:
		c.endLease(api.ControlEvent_END_SERVER_STOPPING, l.lost, nil)
	}
	if c.refresh != nil {
		c.refresh.Stop()
	}
	c.mu.Unlock()
	c.stop()

	// The worker's last jobs, the power-down among them, and the requests
	// beside it, cancelled with the server's context.
	c.work.close()
	c.besides.Wait()

	// The connections closed.
	c.mu.Lock()
	defer c.mu.Unlock()
	for conn := range c.clients {
		conn.Close(api.ControlEvent_END_SERVER_STOPPING)
	}
}
