//
// clock.go: the synchronised state, its queries and its events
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

// The clock counts as synchronised while its last good reply is within the
// interval, and the time one round of queries may take, and nothing has
// been refused since (ARCH-112). A round asks each time server in turn for
// a few samples and takes the first server whose samples all pass
// beevik/ntp's checks (stratum, root distance, no leap alarm), lie within
// MAXDIST's root distance and agree with each other; the guard (guard.go)
// then decides whether its time is taken. The synchronised time is the
// last good reply's carried on by the monotonic clock, so that a
// connection's token expires on time while the network is gone (ARCH-106).

package clock

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/beevik/ntp"
	"golang.org/x/sys/unix"

	"zesdr-server/api"
	"zesdr-server/internal/config"
)

// The rhythm of the queries: every Interval once synchronised, NTP's poll of
// 2^10 s, "about every 17 minutes" (ARCH-112); before that, and after a
// round that failed, again after a delay that doubles from the first retry
// to the most, as RFC 4330 asks a client to back off.
const (
	Interval   = 1024 * time.Second
	retryFirst = 2 * time.Second
	retryMax   = 64 * time.Second
)

// A round's samples per server, each query's time-out, how far the
// samples' offsets may lie apart, and the most root distance a server may
// claim: RFC 5905's MAXDIST, beyond which it selects no peer.
const (
	samples         = 3
	queryTimeout    = 5 * time.Second
	agreement       = 500 * time.Millisecond
	maxRootDistance = 1500 * time.Millisecond
)

// roundBound is the longest one round may take on one server; the
// synchronisation lasts Interval and this, so that the next round's own
// time does not lose it.
const roundBound = samples * queryTimeout

// Clock is the board's clock: its synchronised state and its queries.
type Clock struct {
	// servers are the time servers to ask, in their order.
	servers []string
	// now is the system clock, with its monotonic reading.
	now func() time.Time
	// set sets the system clock.
	set func(time.Time) error
	// changed receives an event at every gain and loss.
	changed func(*api.ClockEvent)
	// wake asks Run for a round now (Reset).
	wake chan struct{}

	mu sync.Mutex
	// synchronisedOnce: a reply was taken since the start; refused: one
	// was refused since the last that was taken.
	synchronisedOnce, refused bool
	// local is the instant of the last good reply on the system clock,
	// with its monotonic reading; remote is the server's time then.
	local, remote time.Time
	// offset and stratum are the last good reply's; server the last asked.
	offset  time.Duration
	stratum uint8
	server  string
	// failures counts the rounds that failed since the last good one; due
	// is the instant of the next round.
	failures int
	due      time.Time
	// reported is the state the last event reported.
	reported bool
	// waiters are the calls of roundNow that the round under way answers.
	waiters []chan *api.TimeReply
	// guard is the floor and the jump forward awaiting agreement.
	guard guard
	// noCapabilityLogged records what is logged once: the system clock
	// not set for want of the capability.
	noCapabilityLogged bool
}

// reply is one round's result: the agreed offset of the server's time from
// the system clock, and the server's stratum.
type reply struct {
	offset  time.Duration
	stratum uint8
}

// New returns the server's clock: it asks servers, the time servers of
// ZESDR_NTP or --ntp (config.Server.NTP: the card's config.json's, else
// DHCP's, which zesdr-launch passes in at the container's start, else
// pool.ntp.org), sets the system clock through CAP_SYS_TIME, keeps its floor
// in paths.ClockFloor, and calls changed at every gain and loss of the
// synchronisation. Nothing is asked before Run.
func New(servers []string, paths config.Paths, changed func(*api.ClockEvent)) *Clock {
	return newClock(servers, time.Now, setSystemClock, changed, paths)
}

// newClock returns a clock that asks servers, reads the time from now, sets
// it with set, reports to changed and keeps its floor in
// paths.ClockFloor, which it reads now.
func newClock(servers []string, now func() time.Time, set func(time.Time) error,
	changed func(*api.ClockEvent), paths config.Paths) *Clock {
	c := &Clock{servers: servers, now: now, set: set, changed: changed, wake: make(chan struct{}, 1)}
	c.guard.load(paths, now())
	return c
}

// Run is the clock's goroutine until ctx ends: a round at once, then at
// each round's due instant and whenever Reset asks; between them, an event
// at every gain and loss of the synchronisation, the loss reported at the
// instant it happens.
func (c *Clock) Run(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		// A round when it is due or asked for.
		select {
		case <-ctx.Done():
			return
		case <-c.wake:
			c.round()
		case <-timer.C:
			if !c.now().Before(c.dueInstant()) {
				c.round()
			}
		}

		// Its event, and the wait for what comes next.
		c.report()
		timer.Reset(c.untilNext())
	}
}

// Now returns the synchronised time, the last good reply's carried on by
// the monotonic clock, and whether the clock is synchronised now
// (auth.Clock). Before the first good reply it returns the system clock
// and false.
func (c *Clock) Now() (time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if !c.synchronisedOnce {
		return now, false
	}
	return c.remote.Add(now.Sub(c.local)), c.synchronised(now)
}

// Reply returns the clock's state as time_get answers it.
func (c *Clock) Reply() *api.TimeReply {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.replyLocked()
}

// roundNow asks for a round now and returns its state: one round at a
// time, so a call while one is under way is answered with that one's
// result. It ends early, with ctx's error and its waiter withdrawn, when ctx
// ends.
func (c *Clock) roundNow(ctx context.Context) (*api.TimeReply, error) {
	// A waiter, and Run woken, under the lock that a round's answer takes.
	waiter := make(chan *api.TimeReply, 1)
	c.mu.Lock()
	c.waiters = append(c.waiters, waiter)
	select {
	case c.wake <- struct{}{}:
	default:
	}
	c.mu.Unlock()

	// The round's state; at ctx's end the waiter withdrawn, so that no
	// cancelled call stays until the round's end.
	select {
	case r := <-waiter:
		return r, nil
	case <-ctx.Done():
		c.mu.Lock()
		c.waiters = slices.DeleteFunc(c.waiters, func(w chan *api.TimeReply) bool { return w == waiter })
		c.mu.Unlock()
		return nil, ctx.Err()
	}
}

// Reset clears the floor and its file, and the jump awaiting
// agreement (clock_reset, of kind KIND_LOCAL: the board's operator's, after a
// forged jump forward), then returns the state after a round (roundNow). No
// other request asks for a round: the clock keeps its own schedule (ARCH-112).
// The clock counts as unsynchronised until that round's reply.
func (c *Clock) Reset(ctx context.Context) (*api.TimeReply, error) {
	c.mu.Lock()
	err := c.guard.clear()
	c.synchronisedOnce = false
	c.mu.Unlock()
	if err != nil {
		return nil, err
	}
	slog.Warn("clock: the floor cleared")
	return c.roundNow(ctx)
}

// round asks the servers, takes the first good reply, and answers the
// waiters with the state that results.
func (c *Clock) round() {
	// The servers in turn, until one answers well.
	var (
		result reply
		server string
		err    = errors.New("no time server")
	)
	for _, server = range c.servers {
		if result, err = c.ask(server); err == nil {
			break
		}
		slog.Warn("clock: no good reply", "server", server, "reason", err)
	}

	// The state, then the waiters, and a wake that came during the round
	// dropped, as the round answered it.
	c.mu.Lock()
	defer c.mu.Unlock()
	c.take(server, result, err)
	state := c.replyLocked()
	for _, waiter := range c.waiters {
		waiter <- state
	}
	c.waiters = nil
	select {
	case <-c.wake:
	default:
	}
}

// ask returns a server's agreed offset from its samples: each passing
// beevik/ntp's checks (Validate: stratum, root distance up to MAXDISP,
// leap alarm), its root distance within MAXDIST, and all within agreement
// of each other; the offset is their median.
func (c *Clock) ask(server string) (reply, error) {
	// The samples, every one of them good.
	offsets := make([]time.Duration, 0, samples)
	var stratum uint8
	for range samples {
		r, err := ntp.QueryWithOptions(server, ntp.QueryOptions{Timeout: queryTimeout, GetSystemTime: c.now})
		if err != nil {
			return reply{}, err
		}
		if err := r.Validate(); err != nil {
			return reply{}, err
		}
		if r.RootDistance > maxRootDistance {
			return reply{}, fmt.Errorf("a root distance of %v, more than %v", r.RootDistance, maxRootDistance)
		}
		offsets = append(offsets, r.ClockOffset)
		stratum = r.Stratum
	}

	// Their agreement, and their median.
	slices.Sort(offsets)
	if spread := offsets[len(offsets)-1] - offsets[0]; spread > agreement {
		return reply{}, fmt.Errorf("samples %v apart, more than %v", spread, agreement)
	}
	return reply{offset: offsets[len(offsets)/2], stratum: stratum}, nil
}

// take updates the state with a round's result from server, its lock held:
// the guard's verdict first; a failure delays the next round, a jump that
// awaits agreement brings it closer, a refusal ends the synchronisation; a
// taken reply synchronises, raises the floor, sets the system clock and
// schedules the next round an Interval on.
func (c *Clock) take(server string, r reply, err error) {
	now := c.now()
	c.server = server
	remote := now.Add(r.offset).Round(0)

	// The guard's verdict on a good reply (guard.go).
	if err == nil {
		err = c.guard.judge(now, remote)
	}
	switch {
	case errors.Is(err, errAwaitingAgreement):
		c.due = now.Add(jumpSpacing)
		slog.Warn("clock: a jump forward awaits agreement", "server", server, "reason", err)
		return
	case errors.Is(err, errBelowFloor):
		c.refused = true
		slog.Warn("clock: reply refused", "server", server, "reason", err)
	}
	if err != nil {
		c.failures++
		c.due = now.Add(config.Doubling(retryFirst, retryMax, c.failures))
		return
	}

	// Taken: the state, the floor, the system clock, the next round.
	c.synchronisedOnce, c.refused, c.failures = true, false, 0
	c.local, c.remote = now, remote
	c.offset, c.stratum = r.offset, r.stratum
	c.due = now.Add(Interval)
	if err := c.guard.raise(now, remote); err != nil {
		slog.Error("clock: the floor not saved", "reason", err)
	}
	c.setSystemClock(c.now().Add(r.offset))
}

// setSystemClock sets the system clock to t; a missing CAP_SYS_TIME is
// logged once, any other failure every time.
func (c *Clock) setSystemClock(t time.Time) {
	err := c.set(t)
	switch {
	case err == nil:
	case errors.Is(err, unix.EPERM):
		if !c.noCapabilityLogged {
			slog.Error("clock: the system clock is not set: no CAP_SYS_TIME", "reason", err)
		}
		c.noCapabilityLogged = true
	default:
		slog.Error("clock: the system clock not set", "reason", err)
	}
}

// synchronised reports, its lock held, whether the clock is synchronised
// at now: a good reply since the start, within Interval and roundBound of
// now, and none refused since.
func (c *Clock) synchronised(now time.Time) bool {
	return c.synchronisedOnce && !c.refused && now.Sub(c.local) <= Interval+roundBound
}

// replyLocked returns the state as TimeReply, its lock held.
func (c *Clock) replyLocked() *api.TimeReply {
	r := &api.TimeReply{
		Synchronised: c.synchronised(c.now()),
		Server:       c.server,
		OffsetUs:     c.offset.Microseconds(),
		Stratum:      uint32(c.stratum),
	}
	if c.synchronisedOnce {
		r.LastSync = c.remote.Unix()
	}
	return r
}

// report sends an event, and logs it, when the synchronisation has been
// gained or lost since the last event.
func (c *Clock) report() {
	c.mu.Lock()
	synchronised := c.synchronised(c.now())
	changed := synchronised != c.reported
	c.reported = synchronised
	event := &api.ClockEvent{Synchronised: synchronised, Server: c.server}
	c.mu.Unlock()

	if !changed {
		return
	}
	slog.Info("clock: synchronisation changed", "synchronised", synchronised, "server", event.Server)
	c.changed(event)
}

// dueInstant returns the instant of the next round.
func (c *Clock) dueInstant() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.due
}

// untilNext returns how long Run waits for what comes next: the next
// round, or, while synchronised, the end of the synchronisation if that is
// earlier, so that its loss is reported when it happens.
func (c *Clock) untilNext() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	next := c.due
	if end := c.local.Add(Interval + roundBound); c.synchronised(now) && end.Before(next) {
		next = end.Add(time.Nanosecond)
	}
	return max(next.Sub(now), 0)
}
