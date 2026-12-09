//
// worker.go: the radio's worker, one request at a time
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

// The radio's worker is one goroutine that runs every handler, one at a
// time, so that no two requests meet in the chip or the registers . It takes
// the lease's own jobs first (the power-up and the power-down), then the
// holder's requests, then the watchers' and the subscriptions' reads: the
// holder waits behind at most one short request of a watcher (ARCH-114). While
// a long job runs, every request that would wait for it is refused as busy,
// those queued at its start among them; the lease's jobs wait for it, as the
// request it waits for is cancelled. A long job clears its mark before it
// answers, so that a request its client sends on the answer is taken, not
// refused.

package control

import (
	"sync"

	"zesdr-server/api"
	"zesdr-server/internal/config"
)

// jobClass is a job's place in the worker's order.
type jobClass int

// The classes, first served first.
const (
	leaseJob jobClass = iota
	holderJob
	watcherJob
	jobClasses
)

// job is one piece of the worker's work.
type job struct {
	class jobClass
	// long is a job that refuses every other request while it runs.
	long bool
	// run does the job, on the worker.
	run func()
	// refuse answers a request that will not run, with err; a lease's job
	// is never refused.
	refuse func(err error)
}

// worker is the radio's worker and its queues.
type worker struct {
	mu     sync.Mutex
	queues [jobClasses][]*job
	long   bool          // a long job runs
	closed bool          // close was called: the queues run out, then the goroutine ends
	wake   chan struct{} // a job queued, or the close
	done   chan struct{} // closed when the goroutine has ended
}

// newWorker returns a worker with its goroutine running.
func newWorker() *worker {
	w := &worker{wake: make(chan struct{}, 1), done: make(chan struct{})}
	go w.loop()
	return w
}

// submit queues j. A request is refused while a long job runs (BUSY),
// a watcher's while WatcherJobs wait already (BUSY, ARCH-114), and every
// request once the worker is closed (CANCELLED); a lease's job is always
// taken.
// It never calls j's functions itself, so that it may be called with
// Control's mutex held.
func (w *worker) submit(j *job) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	// A request that would wait for a long job, or for the end.
	if j.class != leaseJob {
		switch {
		case w.closed:
			return Fail(api.Error_CANCELLED, 0, "the server is stopping")
		case w.long:
			return Fail(api.Error_BUSY, 0, "the radio is running a long request")
		case j.class == watcherJob && len(w.queues[watcherJob]) >= config.WatcherJobs:
			return Fail(api.Error_BUSY, 0, "%d watchers' requests wait already", config.WatcherJobs)
		}
	}

	// Queued, and the goroutine woken.
	w.queues[j.class] = append(w.queues[j.class], j)
	select {
	case w.wake <- struct{}{}:
	default:
	}
	return nil
}

// loop runs the jobs, first class first, until the worker is closed and
// its queues are empty.
func (w *worker) loop() {
	defer close(w.done)
	for {
		j := w.next()
		if j == nil {
			return
		}
		if j.long {
			w.begin()
		}
		j.run()
		w.settle()
	}
}

// next returns the next job, waiting for one; nil once the worker is
// closed and nothing is queued.
func (w *worker) next() *job {
	w.mu.Lock()
	defer w.mu.Unlock()
	for {
		for class := range w.queues {
			if q := w.queues[class]; len(q) > 0 {
				w.queues[class] = q[1:]
				return q[0]
			}
		}
		if w.closed {
			return nil
		}
		w.mu.Unlock()
		<-w.wake
		w.mu.Lock()
	}
}

// begin marks a long job as running and refuses the requests queued
// behind it as busy.
func (w *worker) begin() {
	// The queues of requests taken, under the lock.
	w.mu.Lock()
	w.long = true
	var refused []*job
	for class := holderJob; class < jobClasses; class++ {
		refused = append(refused, w.queues[class]...)
		w.queues[class] = nil
	}
	w.mu.Unlock()

	// Each answered, outside it.
	for _, j := range refused {
		j.refuse(Fail(api.Error_BUSY, 0, "the radio is running a long request"))
	}
}

// settle clears the long mark. A long job calls it just before it sends
// its answer: a request sent on that answer is queued behind what is left
// of the job, not refused BUSY. The loop calls it after every job, for a
// job that answers nothing. It may be called with Control's mutex held, as
// submit may.
func (w *worker) settle() {
	w.mu.Lock()
	w.long = false
	w.mu.Unlock()
}

// close lets the queued jobs run, ends the goroutine and waits for it.
func (w *worker) close() {
	w.mu.Lock()
	w.closed = true
	w.mu.Unlock()
	select {
	case w.wake <- struct{}{}:
	default:
	}
	<-w.done
}
