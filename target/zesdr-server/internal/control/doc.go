//
// doc.go: the package documentation of the lease and the dispatcher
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

// Package control is the radio's one controller at a time (ARCH-107,
// ARCH-108, REQ-RAD-006, REQ-RAD-010): the lease, first come, first served,
// with its queue, its epochs, its heartbeat and its grace; the registry of
// the radio packages' handlers; the dispatcher, which checks a request's
// kind, its epoch and its feature before any handler runs (ARCH-102,
// ARCH-103, ARCH-131); the radio's
// worker, which runs the handlers one at a time, the holder's first, and
// beside it the handlers that touch no radio state; and the events and the
// subscriptions (ARCH-114).
//
// Its interface: Registry, Handle, HandleBeside, Call and Fail, by which a
// package registers its handlers and answers, and Registry.Features, which
// tells the registry what the build has; Peer and Conn, a logged-in
// connection as the transports hand it over; Radio, what the lease
// switches, which internal/radio/port implements; Control, made by New,
// with Open, Dispatch, Heartbeat and Close for the connections,
// Capabilities for a hello, Event for the clock's events, NextPeerID for a
// connection's number and Stop for the server's end.
//
// The lease is a connection's. A grant powers the radio up on the worker
// before its reply; a holder silent for LostAfter, or whose connection
// closed, is lost: its request under way is cancelled, the radio's
// transmit goes off at once on the goroutine that found the loss, not
// queued behind the request, and for Grace no connection holds the lease,
// which the same credential resumes with a new epoch. Every end of a lease
// (a release, the grace's lapse, the credential gone, the server's stop)
// powers the radio down on the worker; the end of a lease held switches
// transmit off at once before, as a loss does.
//
// Its goroutines: the radio's worker; one per request served beside it, while
// it runs; the timers of the lease, of the tokens' expiry and of the
// subscriptions, each a timer's own. Nothing it calls on a Conn waits: a
// Conn's Send, Broadcast and Close queue and return. It uses internal/auth and
// internal/config of the module, and api.
package control
