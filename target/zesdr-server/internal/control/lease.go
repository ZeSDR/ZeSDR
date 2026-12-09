//
// lease.go: the lease, its queue, heartbeat, grace and epochs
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

// The lease of ARCH-107 and ARCH-108, a connection's: free; being granted
// (the radio powering up on the worker for the first in the queue); held,
// its holder's heartbeat timed; in its grace, the holder lost, transmit
// off and no connection holding it; ending, the radio powering down. Its
// epoch counts up at every grant and every resume, so that no earlier
// connection's epoch is the lease's. Every function here runs with
// Control's mutex held, but for powerUp, a job of the worker.

package control

import (
	"bytes"
	"context"
	"crypto/rand"
	"math"
	"time"

	"zesdr-server/api"
	"zesdr-server/internal/auth"
)

// resumeIDSize is the size of a lease's resume id (AcquireControlReply).
const resumeIDSize = 16

// leaseState is where the lease stands.
type leaseState int

// The lease's states.
const (
	leaseFree leaseState = iota
	leaseGranting
	leaseHeld
	leaseGrace
	leaseEnding
)

// waiter is a client's acquire_control in the queue.
type waiter struct {
	client *client
	id     uint64
}

// lease is the lease and its queue.
type lease struct {
	state leaseState
	// owner is the client the lease is granted to (granting; nil when it
	// went meanwhile) or held by (held).
	owner *client
	// lost is the connection that lost the lease, while it is open: in the
	// grace, and while the lease ends after it.
	lost *client
	// credential is the holder's, which a resume must present.
	credential auth.Credential
	epoch      uint64
	resumeID   []byte
	// ctx is the power-up's (granting) or the lease's (held): every
	// holder's request derives from it, and the loss or the end cancels it.
	ctx    context.Context
	cancel context.CancelFunc
	// end cancels the held lease's context with a cause: ErrLeaseEnded at
	// its end.
	end context.CancelCauseFunc
	// beat is the holder's silence timed; lapse is the grace's end, at
	// graceEnds.
	beat, lapse timer
	graceEnds   time.Time
	queue       []waiter
}

// holds reports whether cl holds the lease with epoch.
func (l *lease) holds(cl *client, epoch uint64) bool {
	return l.state == leaseHeld && l.owner == cl && l.epoch == epoch
}

// waits reports whether cl waits in the queue.
func (l *lease) waits(cl *client) bool {
	for _, w := range l.queue {
		if w.client == cl {
			return true
		}
	}
	return false
}

// acquire serves acquire_control: a resume, a refusal, or a place in the
// queue, answered at the grant.
func (c *Control) acquire(cl *client, id uint64, req *api.AcquireControlRequest) error {
	l := &c.lease

	// One lease, and one wait for it, per connection.
	if l.owner == cl || l.waits(cl) {
		return Fail(api.Error_FAILED_PRECONDITION, 0, "this connection holds the lease or waits for it already")
	}

	// A lease lost and resumed, or one asked without waiting.
	if len(req.GetResumeId()) > 0 {
		return c.resume(cl, id, req.GetResumeId())
	}
	if req.GetNoWait() && (l.state != leaseFree || len(l.queue) > 0) {
		return Fail(api.Error_BUSY, 0, "the lease is held, in its grace, or waited for")
	}
	if c.stopping {
		return Fail(api.Error_CANCELLED, 0, "the server is stopping")
	}

	// In the queue, its cancel taking it out; granted at once when the
	// lease is free, its grant coming alone, else told its place behind
	// the others.
	w := waiter{client: cl, id: id}
	l.queue = append(l.queue, w)
	cl.calls[id] = func() { c.leaveQueue(w) }
	c.grantNext()
	if n := len(l.queue); n > 0 && l.queue[n-1] == w {
		c.tellPlaces(n - 1)
	}
	return nil
}

// leaveQueue takes w out of the queue and answers it CANCELLED.
func (c *Control) leaveQueue(w waiter) {
	l := &c.lease
	for i, queued := range l.queue {
		if queued == w {
			l.queue = append(l.queue[:i:i], l.queue[i+1:]...)
			delete(w.client.calls, w.id)
			w.client.fail(w.id, Fail(api.Error_CANCELLED, 0, "acquire_control cancelled"))
			c.tellPlaces(i)
			return
		}
	}
}

// tellPlaces sends the waiters from index from on their places, 1 the
// next.
func (c *Control) tellPlaces(from int) {
	for i := from; i < len(c.lease.queue); i++ {
		w := c.lease.queue[i]
		w.client.send(w.id, &api.Event{Event: &api.Event_Control{Control: &api.ControlEvent{
			Event: &api.ControlEvent_Queued{Queued: uint32(i + 1)}}}})
	}
}

// grantNext begins the grant to the first in the queue, when the lease is
// free: the radio powered up on the worker.
func (c *Control) grantNext() {
	l := &c.lease
	if l.state != leaseFree || len(l.queue) == 0 || c.stopping {
		return
	}

	// The first taken out, the others told their places.
	w := l.queue[0]
	l.queue = l.queue[1:]
	c.tellPlaces(0)

	// The power-up, which its asker's cancel or close cancels.
	l.state, l.owner = leaseGranting, w.client
	l.ctx, l.cancel = context.WithCancel(c.ctx)
	w.client.calls[w.id] = l.cancel
	ctx := l.ctx
	c.work.submit(&job{class: leaseJob, long: true, run: func() { c.powerUp(w, ctx) }})
}

// powerUp powers the radio up for w, on the worker, and grants the lease;
// a power-up that fails, or whose asker went, powers the radio down again
// and passes the lease to the next in the queue.
func (c *Control) powerUp(w waiter, ctx context.Context) {
	// The power-up, and the grant if its asker is there.
	err := c.radio.PowerUp(ctx)
	if err == nil && c.grant(w, ctx) {
		return
	}

	// The radio down again: the chip held in reset (ARCH-108).
	c.radio.PowerDown()

	// The asker answered, its long mark cleared first, and the next in the
	// queue.
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case ctx.Err() != nil:
		err = Fail(api.Error_CANCELLED, 0, "acquire_control cancelled while the radio powered up")
	case !IsFailure(err):
		err = Fail(api.Error_DEVICE_ERROR, 0, "the radio's power-up failed: %v", err)
	}
	l := &c.lease
	l.cancel()
	l.state, l.owner = leaseFree, nil
	delete(w.client.calls, w.id)
	c.work.settle()
	w.client.fail(w.id, err)
	c.grantNext()
}

// grant gives the lease to w after its power-up, unless its asker
// cancelled or went: a new epoch and resume id, the holder's heartbeat
// timed, everyone told, then the reply. It reports whether it granted.
func (c *Control) grant(w waiter, ctx context.Context) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	l := &c.lease
	if l.owner != w.client || ctx.Err() != nil {
		return false
	}

	// The lease, held.
	delete(w.client.calls, w.id)
	l.cancel()
	l.resumeID = make([]byte, resumeIDSize)
	rand.Read(l.resumeID)
	c.hold(w.client)

	// The power-up's long mark cleared, then told to everyone and the
	// reply, so that the holder's first request is not refused BUSY.
	c.work.settle()
	c.broadcast(c.leaseEvent(), nil)
	w.client.reply(w.id, &api.Response{Reply: &api.Response_AcquireControl{AcquireControl: &api.AcquireControlReply{
		Epoch: l.epoch, ResumeId: l.resumeID}}})
	return true
}

// hold makes cl the lease's holder with a new epoch and context, its
// heartbeat timed.
func (c *Control) hold(cl *client) {
	l := &c.lease
	l.epoch++
	l.state, l.owner, l.lost, l.credential = leaseHeld, cl, nil, cl.peer.Credential
	ctx, end := context.WithCancelCause(c.ctx)
	l.ctx, l.end = ctx, end
	l.cancel = func() { end(nil) }
	c.armBeat(cl)
}

// armBeat times the holder cl's silence: LostAfter without a heartbeat
// loses the lease.
func (c *Control) armBeat(cl *client) {
	epoch := c.lease.epoch
	c.lease.beat = c.clock.AfterFunc(LostAfter, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.lease.holds(cl, epoch) {
			c.loseLease(cl)
		}
	})
}

// resume gives a lease in its grace to cl, which presents its resume id
// and its credential (ARCH-107): a new epoch on cl's connection, the
// radio's settings as they were, transmit off.
func (c *Control) resume(cl *client, id uint64, resumeID []byte) error {
	l := &c.lease

	// The grace's id, and its holder's credential: the same key, token or
	// Unix user, and the web password, which all browsers share.
	if l.state != leaseGrace || !bytes.Equal(resumeID, l.resumeID) {
		return Fail(api.Error_INVALID_ARGUMENT, 0, "the resume id is not that of a lease in its grace")
	}
	if cl.peer.Credential.Kind != l.credential.Kind || cl.peer.Credential.ID != l.credential.ID {
		return Fail(api.Error_INVALID_ARGUMENT, 0, "the lease in its grace is another credential's")
	}

	// The lease, held again.
	l.lapse.Stop()
	c.hold(cl)
	c.broadcast(c.leaseEvent(), nil)
	cl.reply(id, &api.Response{Reply: &api.Response_AcquireControl{AcquireControl: &api.AcquireControlReply{
		Epoch: l.epoch, ResumeId: l.resumeID, Resumed: true}}})
	return nil
}

// loseLease loses the held lease (ARCH-107): the request under way
// cancelled, transmit off at once, on this goroutine and not queued
// behind the request, then the grace, in which no connection holds the
// lease. open is the holder's client while its connection is open, else
// nil.
func (c *Control) loseLease(open *client) {
	l := &c.lease

	// The request under way cancelled, transmit off at once, and what
	// follows it on the worker, behind the cancelled handler.
	l.cancel()
	l.beat.Stop()
	c.radio.TransmitOff()
	c.work.submit(&job{class: leaseJob, run: c.radio.TransmitLost})

	// The grace, timed.
	l.state, l.owner, l.lost = leaseGrace, nil, open
	epoch := l.epoch
	l.lapse = c.clock.AfterFunc(GracePeriod, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.lease.state == leaseGrace && c.lease.epoch == epoch {
			c.endLease(api.ControlEvent_END_LAPSED, c.lease.lost, nil)
		}
	})
	l.graceEnds = c.clock.Now().Add(GracePeriod)
	c.broadcast(c.leaseEvent(), nil)
}

// endLease ends the lease held or in its grace (ARCH-108): the request
// under way cancelled, transmit off at once as at a loss, the radio powered
// down on the worker, then ended told to to (the holder, while its
// connection is open), done called (a release's reply), everyone told, and
// the next in the queue granted.
func (c *Control) endLease(end api.ControlEvent_End, to *client, done func()) {
	l := &c.lease

	// The lease's requests and timers ended, the requests' cause the end.
	l.end(ErrLeaseEnded)
	for _, t := range []timer{l.beat, l.lapse} {
		if t != nil {
			t.Stop()
		}
	}

	// A lease held: transmit off at once, not queued behind the request
	// under way, which may not return before the power-down is due
	// (ARCH-107, ARCH-108); a lease in its grace lost it already.
	if l.state == leaseHeld {
		c.radio.TransmitOff()
	}
	l.state, l.owner = leaseEnding, nil

	// The power-down, then the rest.
	c.work.submit(&job{class: leaseJob, run: func() {
		c.radio.PowerDown()
		c.mu.Lock()
		defer c.mu.Unlock()
		if to != nil && c.clients[to.conn] == to {
			to.send(0, &api.Event{Event: &api.Event_Control{Control: &api.ControlEvent{
				Event: &api.ControlEvent_Ended{Ended: end}}}})
		}
		if done != nil {
			done()
		}
		l.state, l.lost, l.resumeID, l.credential = leaseFree, nil, nil, auth.Credential{}
		c.broadcast(c.leaseEvent(), nil)
		c.grantNext()
	}})
}

// release serves release_control: the holder's lease, by its epoch, ended
// (ARCH-108), answered once the radio is down.
func (c *Control) release(cl *client, id, epoch uint64) error {
	if !c.lease.holds(cl, epoch) {
		return Fail(api.Error_NOT_CONTROLLER, 0, "release_control needs the lease, with its epoch")
	}
	cl.calls[id] = func() {}
	c.endLease(api.ControlEvent_END_RELEASED, cl, func() {
		delete(cl.calls, id)
		cl.reply(id, &api.Response{Reply: &api.Response_ReleaseControl{ReleaseControl: &api.ReleaseControlReply{}}})
	})
	return nil
}

// leaseEvent returns the lease as it stands, as the event every client is
// told.
func (c *Control) leaseEvent() *api.Event {
	l := &c.lease
	state := &api.LeaseState{State: api.ControlEvent_STATE_FREE, Epoch: l.epoch, Waiting: uint32(len(l.queue))}
	switch l.state {
	case leaseHeld:
		state.State, state.Holder = api.ControlEvent_STATE_HELD, holderName(l.credential)
	case leaseGrace:
		state.State, state.Holder = api.ControlEvent_STATE_GRACE, holderName(l.credential)
		state.GraceS = uint32(math.Ceil(l.graceEnds.Sub(c.clock.Now()).Seconds()))
	}
	return &api.Event{Event: &api.Event_Control{Control: &api.ControlEvent{
		Event: &api.ControlEvent_Lease{Lease: state}}}}
}

// holderName returns the holder for a person: the credential's kind and
// its fingerprint or token id, the Unix user, or the web password.
func holderName(cred auth.Credential) string {
	switch cred.Kind {
	case api.Credential_CREDENTIAL_KEY:
		return "key " + cred.ID
	case api.Credential_CREDENTIAL_TOKEN:
		return "token " + cred.ID
	default:
		return cred.ID
	}
}
