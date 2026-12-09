//
// registry.go: the handlers of the requests, and how they answer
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

// Every request but the session's has one handler, a function of the radio
// package that owns it, registered at start and read-only after (the block
// page's "The handler and its registration"). A handler is registered by the
// oneof wrappers of its request and its reply, so that the compiler checks
// what it takes and returns; Handle finds the request's field in the
// envelope's descriptor once, at start, and with it the field's kind and
// whether it is long (ARCH-102). A field without a kind a handler serves, and
// a long request that is not the holder's, are refused at start. A handler
// that touches no radio state, the clock's and the credentials', is
// registered beside the radio's worker instead, by HandleBeside, and a
// holder's request never is (ARCH-114). A request of a feature the build
// leaves out has no handler: Features tells the registry what the build
// has before any is registered, and a handler of a feature left out is
// refused at start (ARCH-131). A handler answers with its reply, or with
// the error Fail made; any other error is INTERNAL.

package control

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"syscall"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"zesdr-server/api"
)

// The oneofs of the envelope and of the reply, by their names in the
// .proto (the credential calls take them too), and their fields in the
// generated structs.
const (
	RequestOneof protoreflect.Name = "request"
	ReplyOneof   protoreflect.Name = "reply"
	requestField                   = "Request"
	replyField                     = "Reply"
)

// handler is one registered request: its field, its kind and length,
// whether it only reads (its option reads), whether it runs beside the
// worker, and the function that runs it.
type handler struct {
	field  protoreflect.FieldDescriptor
	kind   api.Kind
	long   bool
	reads  bool
	beside bool
	run    func(call *Call, m *api.ClientMessage) (*api.Response, error)
}

// Registry maps each request of the envelope to its one handler, and
// knows which features the build has. Filled at start, read-only after.
type Registry struct {
	handlers map[protoreflect.Name]*handler
	has      func(feature string) bool
}

// NewRegistry returns an empty registry of a build that has every
// feature, until Features says otherwise.
func NewRegistry() *Registry {
	return &Registry{handlers: map[protoreflect.Name]*handler{}, has: func(string) bool { return true }}
}

// Features tells r which features the build has, has reporting it by a
// feature's name (regs' Feature.Has): before any handler is registered,
// so that none of a feature left out is (ARCH-131).
func (r *Registry) Features(has func(feature string) bool) {
	r.has = has
}

// refusal returns UNIMPLEMENTED for a request of field when the build
// leaves its feature out, its reason naming the feature; nil when the
// request has no feature or the build has it (ARCH-131).
func (r *Registry) refusal(field protoreflect.FieldDescriptor) error {
	feature := featureOf(field)
	if feature == "" || r.has(feature) {
		return nil
	}
	return Fail(api.Error_UNIMPLEMENTED, 0, "the gateware has no %s: this build leaves it out", feature)
}

// split returns names in two, in their order: those whose handler runs on
// the worker, a name without a handler among them, and those whose handler
// runs beside it (ARCH-114).
func (r *Registry) split(names []protoreflect.Name) (worker, beside []protoreflect.Name) {
	for _, name := range names {
		if h := r.handlers[name]; h != nil && h.beside {
			beside = append(beside, name)
		} else {
			worker = append(worker, name)
		}
	}
	return worker, beside
}

// Handle registers h for the request whose oneof wrapper of
// api.ClientMessage is Req (*api.ClientMessage_RxSet); Rep is the reply's
// wrapper of api.Response (*api.Response_RxSet). It panics at start on a
// type that is no such wrapper, on a reply that is not the request's, and
// on a request registered twice.
func Handle[Req, Rep any](r *Registry, h func(call *Call, req Req) (Rep, error)) {
	register(r, h, false)
}

// HandleBeside registers h as Handle does, for a request whose handler
// touches no radio state: it runs on a goroutine of its own beside the
// radio's worker, under the server's context, counted among its client's
// requests under way, and Stop waits for it (ARCH-114). It panics at start
// on a request of KIND_HOLDER.
func HandleBeside[Req, Rep any](r *Registry, h func(call *Call, req Req) (Rep, error)) {
	register(r, h, true)
}

// register registers h for the request whose wrapper is Req, on the worker
// or beside it, with Handle's and HandleBeside's checks.
func register[Req, Rep any](r *Registry, h func(call *Call, req Req) (Rep, error), beside bool) {
	// The two fields, each found by putting an empty wrapper into its oneof.
	request := wrapperField[Req](&api.ClientMessage{}, requestField, RequestOneof)
	reply := wrapperField[Rep](&api.Response{}, replyField, ReplyOneof)
	if request.Name() != reply.Name() {
		panic(fmt.Sprintf("control: the reply %s is not the request %s's", reply.Name(), request.Name()))
	}
	if r.handlers[request.Name()] != nil {
		panic(fmt.Sprintf("control: %s registered twice", request.Name()))
	}
	if err := r.refusal(request); err != nil {
		panic(fmt.Sprintf("control: %s registered: %v", request.Name(), err))
	}

	// A kind a handler serves; beside the worker never the holder's, which
	// touches the radio; on the worker a long request only the holder's, as
	// there it refuses every other request, the holder's too (ARCH-114).
	kind, long := kindOf(request), longOf(request)
	switch {
	case kind != api.Kind_KIND_WATCHER && kind != api.Kind_KIND_HOLDER && kind != api.Kind_KIND_LOCAL:
		panic(fmt.Sprintf("control: %s is of kind %v, which no handler serves", request.Name(), kind))
	case beside && kind == api.Kind_KIND_HOLDER:
		panic(fmt.Sprintf("control: %s is the holder's: it runs on the worker, never beside it", request.Name()))
	case !beside && long && kind != api.Kind_KIND_HOLDER:
		panic(fmt.Sprintf("control: %s is long and not the holder's: the worker would refuse the holder for it",
			request.Name()))
	}

	// The handler, which takes the request's wrapper out of the envelope
	// and puts its reply's into a Response.
	r.handlers[request.Name()] = &handler{
		field:  request,
		kind:   kind,
		long:   long,
		reads:  proto.GetExtension(request.Options(), api.E_Reads).(bool),
		beside: beside,
		run: func(call *Call, m *api.ClientMessage) (*api.Response, error) {
			rep, err := h(call, any(m.GetRequest()).(Req))
			if err != nil {
				return nil, err
			}

			// The reply, which must hold its message.
			wrapper := reflect.ValueOf(rep)
			if wrapper.IsNil() || wrapper.Elem().Field(0).IsNil() {
				return nil, fmt.Errorf("%s's handler returned no reply", request.Name())
			}
			response := &api.Response{}
			reflect.ValueOf(response).Elem().FieldByName(replyField).Set(wrapper)
			return response, nil
		},
	}
}

// wrapperField returns the field of m's oneof named oneof whose wrapper is
// W, found by setting an empty W, its message made, into m's struct field
// named field; it panics on a W that is no wrapper of that oneof.
func wrapperField[W any](m proto.Message, field string, oneof protoreflect.Name) protoreflect.FieldDescriptor {
	// The wrapper: a pointer to a struct of one field, the message.
	t := reflect.TypeFor[W]()
	slot := reflect.ValueOf(m).Elem().FieldByName(field)
	if t.Kind() != reflect.Pointer || t.Elem().Kind() != reflect.Struct || t.Elem().NumField() != 1 ||
		!t.AssignableTo(slot.Type()) {
		panic(fmt.Sprintf("control: %v is no wrapper of %T's %s", t, m, oneof))
	}
	w := reflect.New(t.Elem())
	w.Elem().Field(0).Set(reflect.New(t.Elem().Field(0).Type.Elem()))

	// Its field, as the descriptor sees it.
	slot.Set(w)
	reflected := m.ProtoReflect()
	return reflected.WhichOneof(reflected.Descriptor().Oneofs().ByName(oneof))
}

// kindOf returns the kind of a field of ClientMessage.request, its option
// (ARCH-102).
func kindOf(field protoreflect.FieldDescriptor) api.Kind {
	return proto.GetExtension(field.Options(), api.E_Kind).(api.Kind)
}

// longOf returns whether a field of ClientMessage.request may run for more
// than a second, its option.
func longOf(field protoreflect.FieldDescriptor) bool {
	return proto.GetExtension(field.Options(), api.E_Long).(bool)
}

// featureOf returns the feature of a field of ClientMessage.request, its
// option; empty for a request every build serves (ARCH-131).
func featureOf(field protoreflect.FieldDescriptor) string {
	return proto.GetExtension(field.Options(), api.E_Feature).(string)
}

// Call is one request as its handler sees it.
type Call struct {
	ctx    context.Context
	id     uint64
	client *client
}

// Context is done when the request is cancelled: by Cancel, by the loss
// or the end of its lease, by the server's stop.
func (c *Call) Context() context.Context {
	return c.ctx
}

// Progress sends p as an event of this request; it is never dropped. A
// call with no client, a subscription's read, sends nothing.
func (c *Call) Progress(p *api.Progress) {
	if c.client != nil {
		c.client.send(c.id, &api.Event{Event: &api.Event_Progress{Progress: p}})
	}
}

// Peer returns the connection the request came on; a subscription's read
// has the zero Peer.
func (c *Call) Peer() Peer {
	if c.client == nil {
		return Peer{}
	}
	return c.client.peer
}

// failure is the error a handler answers with.
type failure struct {
	code   api.Error_Code
	res    syscall.Errno
	reason string
	// capabilities are UNIMPLEMENTED's, the connection's requests.
	capabilities []string
}

// Error returns the failure's reason.
func (f *failure) Error() string {
	return f.reason
}

// errnos is each code's own errno, the .proto's Error.res, for a failure
// that names none closer.
var errnos = map[api.Error_Code]syscall.Errno{
	api.Error_UNIMPLEMENTED:       syscall.ENOSYS,
	api.Error_INVALID_ARGUMENT:    syscall.EINVAL,
	api.Error_BUSY:                syscall.EBUSY,
	api.Error_NOT_CONTROLLER:      syscall.EPERM,
	api.Error_UNAUTHENTICATED:     syscall.EACCES,
	api.Error_FAILED_PRECONDITION: syscall.ENOTCONN,
	api.Error_LOCAL_ONLY:          syscall.EPERM,
	api.Error_DEVICE_ERROR:        syscall.EIO,
	api.Error_CANCELLED:           syscall.ECANCELED,
	api.Error_INTERNAL:            syscall.EIO,
}

// Fail returns the error a handler answers with: its code, the errno of
// the reply's `res` (0 for the code's own), and its reason for a person.
func Fail(code api.Error_Code, res syscall.Errno, format string, args ...any) error {
	if res == 0 {
		res = errnos[code]
	}
	return &failure{code: code, res: res, reason: fmt.Sprintf(format, args...)}
}

// IsFailure reports whether err is, or wraps, a Fail's.
func IsFailure(err error) bool {
	var f *failure
	return errors.As(err, &f)
}

// ErrorOf returns the reply's Error of err: a Fail's, or INTERNAL, logged,
// for any other error. The transports answer with it as the handlers do.
func ErrorOf(err error) *api.Error {
	var f *failure
	if !errors.As(err, &f) {
		slog.Error("a request failed inside the server", "error", err)
		f = Fail(api.Error_INTERNAL, 0, "internal error: %v", err).(*failure)
	}
	return &api.Error{Code: f.code, Reason: f.reason, Res: -int32(f.res), Capabilities: f.capabilities}
}
