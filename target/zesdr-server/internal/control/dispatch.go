//
// dispatch.go: the dispatcher's checks, and a request's run on the worker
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

// The dispatcher checks every request before any handler runs (ARCH-102,
// ARCH-103, ARCH-107, ARCH-131): its id, that the server knows it, its kind
// read from its field's option (a field without one is refused), that the
// build has its feature, read from its field's option too, KIND_LOCAL only
// from the board's Unix socket, KIND_HOLDER only from the lease's connection
// with the lease's epoch, and no more requests under way per client than
// the shared constants allow (ARCH-114). The
// session's requests are served here and by the lease; every other one is
// queued for its handler on the worker, or run beside it on a goroutine of
// its own when its handler was registered so. A request of the holder's that
// succeeded is told to every other client as Changed, but one whose field's
// option reads marks it as changing nothing (info).

package control

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/protobuf/reflect/protoreflect"

	"zesdr-server/api"
	"zesdr-server/internal/config"
)

// The session's requests that control serves, by their fields' names.
var (
	acquireName   = sessionName[*api.ClientMessage_AcquireControl]()
	releaseName   = sessionName[*api.ClientMessage_ReleaseControl]()
	cancelName    = sessionName[*api.ClientMessage_Cancel]()
	subscribeName = sessionName[*api.ClientMessage_Subscribe]()
)

// sessionName returns the name of the request field whose wrapper is W.
func sessionName[W any]() protoreflect.Name {
	return wrapperField[W](&api.ClientMessage{}, requestField, RequestOneof).Name()
}

// requests is the envelope's oneof of requests.
var requests = (&api.ClientMessage{}).ProtoReflect().Descriptor().Oneofs().ByName(RequestOneof)

// Dispatch serves one message of conn after its login: answered at once
// when a check refuses it, else served or queued for its handler.
func (c *Control) Dispatch(conn Conn, m *api.ClientMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if cl := c.clients[conn]; cl != nil {
		if err := c.dispatch(cl, m); err != nil {
			cl.fail(m.GetId(), err)
		}
	}
}

// dispatch checks m and serves it, with the mutex held; an error is m's
// answer.
func (c *Control) dispatch(cl *client, m *api.ClientMessage) error {
	// The id: never 0, and none of a request under way.
	if m.GetId() == 0 || cl.calls[m.GetId()] != nil {
		return Fail(api.Error_INVALID_ARGUMENT, 0, "request id %d is 0 or under way", m.GetId())
	}

	// A request the server knows, of a kind this connection may make.
	reflected := m.ProtoReflect()
	field := reflected.WhichOneof(requests)
	if field == nil {
		return c.unimplemented(cl, "no request this server knows")
	}
	kind := kindOf(field)
	switch kind {
	case api.Kind_KIND_SESSION, api.Kind_KIND_WATCHER, api.Kind_KIND_HOLDER:
	case api.Kind_KIND_LOCAL:
		if !cl.peer.Local {
			return Fail(api.Error_LOCAL_ONLY, 0, "%s is served on the board's Unix socket alone", field.Name())
		}
	default:
		return Fail(api.Error_INTERNAL, 0, "%s has no kind: it is served to no one", field.Name())
	}

	// A request of a feature the build has, before any handler (ARCH-131).
	if err := c.registry.refusal(field); err != nil {
		f := err.(*failure)
		f.capabilities = c.Capabilities(cl.peer)
		return f
	}

	// A bounded number under way per client, cancel always served
	// (ARCH-114).
	if field.Name() != cancelName && len(cl.calls) >= config.RequestsUnderWay {
		return Fail(api.Error_BUSY, 0, "%d requests under way already", len(cl.calls))
	}

	// The session's own.
	switch field.Name() {
	case acquireName:
		return c.acquire(cl, m.GetId(), m.GetAcquireControl())
	case releaseName:
		return c.release(cl, m.GetId(), m.GetEpoch())
	case cancelName:
		return c.cancel(cl, m.GetId(), m.GetCancel())
	case subscribeName:
		return c.subscribe(cl, m.GetId(), m.GetSubscribe())
	}

	// The holder's, with the lease's epoch, and a handler for it.
	if kind == api.Kind_KIND_HOLDER && !c.lease.holds(cl, m.GetEpoch()) {
		return Fail(api.Error_NOT_CONTROLLER, 0, "%s needs the lease, with its epoch", field.Name())
	}
	h := c.registry.handlers[field.Name()]
	if h == nil {
		return c.unimplemented(cl, fmt.Sprintf("%s is not served", field.Name()))
	}
	if h.beside {
		return c.beside(cl, m, h)
	}
	return c.submit(cl, m, h)
}

// beside runs m's handler h on a goroutine of its own beside the worker,
// with the mutex held: under the server's context, among cl's requests
// under way until it is answered, and counted for Stop, which refuses it
// once it has begun (ARCH-114).
func (c *Control) beside(cl *client, m *api.ClientMessage, h *handler) error {
	// None once the stop has begun, so that Stop's wait sees every one.
	if c.stopping {
		return Fail(api.Error_CANCELLED, 0, "the server is stopping")
	}

	// Its context, cancelled by cancel or the stop, and its run.
	ctx, cancel := context.WithCancel(c.ctx)
	id := m.GetId()
	cl.calls[id] = cancel
	c.besides.Go(func() {
		response, err := c.run(h, &Call{ctx: ctx, id: id, client: cl}, m)
		c.finish(cl, id, response, err)
	})
	return nil
}

// unimplemented returns UNIMPLEMENTED with the capabilities of cl's
// connection (REQ-RAD-012).
func (c *Control) unimplemented(cl *client, reason string) error {
	f := Fail(api.Error_UNIMPLEMENTED, 0, "%s", reason).(*failure)
	f.capabilities = c.Capabilities(cl.peer)
	return f
}

// Capabilities returns the names of the requests a connection of peer may
// make, in the envelope's order: the session's, those with a handler, a
// KIND_LOCAL one on the Unix socket alone (HelloReply.capabilities); none
// of a feature the build leaves out, which has no handler (ARCH-131). The
// registry is read-only, so no lock is needed.
func (c *Control) Capabilities(peer Peer) []string {
	var names []string
	fields := requests.Fields()
	for i := range fields.Len() {
		field := fields.Get(i)
		kind := kindOf(field)
		handled := c.registry.handlers[field.Name()] != nil && c.registry.refusal(field) == nil
		served := kind == api.Kind_KIND_SESSION || handled
		if served && (kind != api.Kind_KIND_LOCAL || peer.Local) {
			names = append(names, string(field.Name()))
		}
	}
	return names
}

// submit queues m for its handler h on the worker: a holder's request
// under the lease's context, a watcher's under the server's.
func (c *Control) submit(cl *client, m *api.ClientMessage, h *handler) error {
	// Its context, cancelled by cancel, the lease's end or the stop.
	parent, class := c.ctx, watcherJob
	if h.kind == api.Kind_KIND_HOLDER {
		parent, class = c.lease.ctx, holderJob
	}
	ctx, cancel := context.WithCancel(parent)

	// Queued, or refused at once.
	id := m.GetId()
	err := c.work.submit(&job{
		class: class, long: h.long,
		run: func() {
			call := &Call{ctx: ctx, id: id, client: cl}
			response, err := c.run(h, call, m)
			// The long mark, if this request set it, cleared before its answer.
			c.work.settle()
			c.finish(cl, id, response, err)
			if err == nil && h.kind == api.Kind_KIND_HOLDER && !h.reads {
				c.changed(cl, h.field.Name(), m.GetEpoch())
			}
		},
		refuse: func(err error) { c.finish(cl, id, nil, err) },
	})
	if err != nil {
		cancel()
		return err
	}
	cl.calls[id] = cancel
	return nil
}

// run runs h for m, on the worker or beside it, unless the call was
// cancelled while it waited; a handler's panic is its INTERNAL error.
func (c *Control) run(h *handler, call *Call, m *api.ClientMessage) (response *api.Response, err error) {
	if call.ctx.Err() != nil {
		return nil, Fail(api.Error_CANCELLED, 0, "%s cancelled before it ran", h.field.Name())
	}
	defer func() {
		if p := recover(); p != nil {
			response, err = nil, fmt.Errorf("%s panicked: %v", h.field.Name(), p)
		}
	}()
	return h.run(call, m)
}

// finish answers the request id of cl with its response or err, and ends
// its call.
func (c *Control) finish(cl *client, id uint64, response *api.Response, err error) {
	c.mu.Lock()
	if cancel := cl.calls[id]; cancel != nil {
		delete(cl.calls, id)
		cancel()
	}
	c.mu.Unlock()

	// A handler's UNIMPLEMENTED with the capabilities, as the dispatcher's
	// (a slot whose user is not built, ARCH-131).
	var f *failure
	if errors.As(err, &f) && f.code == api.Error_UNIMPLEMENTED && f.capabilities == nil {
		f.capabilities = c.Capabilities(cl.peer)
	}
	if err != nil {
		cl.fail(id, err)
		return
	}
	cl.reply(id, response)
}

// changed tells every client but the holder that its request name changed
// something, under the epoch.
func (c *Control) changed(holder *client, name protoreflect.Name, epoch uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.broadcast(&api.Event{Event: &api.Event_Changed{Changed: &api.Changed{Request: string(name), Epoch: epoch}}},
		holder)
}

// cancel serves cancel: the client's request id cancelled if it is under
// way; it then answers itself.
func (c *Control) cancel(cl *client, id uint64, req *api.CancelRequest) error {
	cancel, found := cl.calls[req.GetRequestId()]
	if found {
		cancel()
	}
	cl.reply(id, &api.Response{Reply: &api.Response_Cancel{Cancel: &api.CancelReply{Found: found}}})
	return nil
}
