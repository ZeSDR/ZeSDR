//
// subscribe.go: the subscriptions, served from what the worker read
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

// A subscription names reads of the gateware's state that take no
// argument, each once and SubscriptionReads at most, and an interval
// (ARCH-114, SubscribeRequest). Each subscribed read is refreshed once per
// the shortest interval any subscriber asked, one read for all of them:
// on the worker, as a watcher's job between the other requests and none
// while a long one runs; a read registered beside the worker (time_get)
// beside it, on a goroutine of its own (ARCH-114). Each subscriber gets a
// Snapshot at its own interval, built from what was last read, never by a
// read of its own.

package control

import (
	"slices"
	"time"

	"google.golang.org/protobuf/reflect/protoreflect"

	"zesdr-server/api"
	"zesdr-server/internal/config"
)

// The interval of a subscription, in milliseconds (SubscribeRequest).
const (
	intervalMinMs     = 100
	intervalMaxMs     = 60000
	intervalDefaultMs = 1000
)

// subscribable holds the reads a subscription may name, as
// SubscribeRequest.requests lists them in the .proto: the reads of the
// gateware's state that take no argument, and the clock's.
var subscribable = map[protoreflect.Name]bool{
	"net_get": true, "stream_get": true, "slot_get": true, "spectrum_get": true,
	"downmix_get": true, "enable_get": true, "prbs_status": true, "time_get": true,
}

// subscription is a client's subscribed reads, in their order, and its
// interval's timer.
type subscription struct {
	requests []protoreflect.Name
	interval time.Duration
	tick     timer
}

// subscribe serves subscribe: the client's subscription replaced, or
// ended by an empty list.
func (c *Control) subscribe(cl *client, id uint64, req *api.SubscribeRequest) error {
	// The names, bounded, each a read a subscription takes, each once.
	if len(req.GetRequests()) > config.SubscriptionReads {
		return Fail(api.Error_INVALID_ARGUMENT, 0, "a subscription of more than %d reads", config.SubscriptionReads)
	}
	names := make([]protoreflect.Name, len(req.GetRequests()))
	for i, name := range req.GetRequests() {
		names[i] = protoreflect.Name(name)
		switch {
		case !subscribable[names[i]]:
			return Fail(api.Error_INVALID_ARGUMENT, 0, "%q is no read a subscription takes", name)
		case slices.Contains(names[:i], names[i]):
			return Fail(api.Error_INVALID_ARGUMENT, 0, "%q named twice", name)
		}
	}

	// The interval.
	ms := req.GetIntervalMs()
	if ms == 0 {
		ms = intervalDefaultMs
	}
	if ms < intervalMinMs || ms > intervalMaxMs {
		return Fail(api.Error_INVALID_ARGUMENT, 0, "interval_ms %d is not 100 to 60000", ms)
	}

	// The subscription before ended, the new one timed, and a refresh at
	// once, so that its first snapshot has its reads.
	c.unsubscribe(cl)
	if len(names) > 0 {
		sub := &subscription{requests: names, interval: time.Duration(ms) * time.Millisecond}
		cl.subscription = sub
		c.armSnapshot(cl, sub)
		c.refreshReads()
	}
	cl.reply(id, &api.Response{Reply: &api.Response_Subscribe{Subscribe: &api.SubscribeReply{IntervalMs: ms}}})
	return nil
}

// unsubscribe ends cl's subscription, if it has one.
func (c *Control) unsubscribe(cl *client) {
	if cl.subscription != nil {
		cl.subscription.tick.Stop()
		cl.subscription = nil
	}
}

// armSnapshot times cl's next snapshot of sub.
func (c *Control) armSnapshot(cl *client, sub *subscription) {
	sub.tick = c.clock.AfterFunc(sub.interval, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if cl.subscription == sub {
			c.snapshot(cl, sub)
			c.armSnapshot(cl, sub)
		}
	})
}

// snapshot sends cl a Snapshot of sub's reads, as the worker last read
// them; a read not yet made has no response.
func (c *Control) snapshot(cl *client, sub *subscription) {
	readings := make([]*api.Reading, len(sub.requests))
	for i, name := range sub.requests {
		readings[i] = &api.Reading{Request: string(name), Response: c.reads[name]}
	}
	cl.conn.Broadcast(eventMessage(&api.Event{Event: &api.Event_Snapshot{Snapshot: &api.Snapshot{Readings: readings}}}))
}

// refreshReads makes one read of every subscribed request, on the worker
// or beside it as its handler is registered, and times the next at the
// shortest interval; with no subscription left, it stops. Called with the
// mutex held.
func (c *Control) refreshReads() {
	// What is subscribed, and how often.
	var names []protoreflect.Name
	var interval time.Duration
	for _, cl := range c.clients {
		if sub := cl.subscription; sub != nil {
			names = append(names, sub.requests...)
			if interval == 0 || sub.interval < interval {
				interval = sub.interval
			}
		}
	}
	if c.refresh != nil {
		c.refresh.Stop()
		c.refresh = nil
	}
	if len(names) == 0 {
		return
	}
	slices.Sort(names)
	names = slices.Compact(names)

	// The reads beside the worker on a goroutine of their own, none once
	// the stop has begun, so that Stop's wait sees every one; the others
	// on the worker, skipped while a long request runs. Then the next
	// refresh.
	worker, beside := c.registry.split(names)
	if len(beside) > 0 && !c.stopping {
		c.besides.Go(func() { c.read(beside) })
	}
	if len(worker) > 0 {
		c.work.submit(&job{class: watcherJob, run: func() { c.read(worker) }, refuse: func(error) {}})
	}
	c.refresh = c.clock.AfterFunc(interval, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.refreshReads()
	})
}

// read runs each of names' handlers, on the worker or beside it as
// refreshReads chose, as a read of no client under the server's context,
// and keeps its reply or error for the snapshots.
func (c *Control) read(names []protoreflect.Name) {
	for _, name := range names {
		// The request, an empty message of its field.
		field := requests.Fields().ByName(name)
		m := &api.ClientMessage{}
		reflected := m.ProtoReflect()
		reflected.Set(field, reflected.NewField(field))

		// Its handler's answer, or the refusal of a feature the build
		// leaves out, as the read itself is answered (ARCH-131).
		var response *api.Response
		err := c.registry.refusal(field)
		h := c.registry.handlers[name]
		switch {
		case err == nil && h != nil:
			response, err = c.run(h, &Call{ctx: c.ctx}, m)
		case err == nil:
			err = Fail(api.Error_UNIMPLEMENTED, 0, "%s is not served", name)
		}
		if err != nil {
			response = &api.Response{Reply: &api.Response_Error{Error: ErrorOf(err)}}
		}

		// Kept.
		c.mu.Lock()
		c.reads[name] = response
		c.mu.Unlock()
	}
}
