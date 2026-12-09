#
# control.py: the lease as a context manager, released on every way out
#
# Copyright (c) 2026 Milosch Meriac <meriac@bitqan.ae>
#    developed at Bitqan Systems Design (bitqan.ae)
#         From Idea to Manufacturable Product
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#
# SPDX-License-Identifier: Apache-2.0
#
#
# The lease from the client's side (ARCH-107, ARCH-108, REQ-HOST-004):
# entering asks for it, or resumes one this credential lost within its
# grace, and waits, each place in the line reported; Ctrl-C while waiting
# leaves the line, and a grant that crossed the cancel is
# given back. Leaving, by the block's end, an exception or Ctrl-C,
# releases it and waits for the reply, which comes once the server has
# powered the radio down; a Ctrl-C during that wait is held back until
# the reply is in. A process killed outright sends nothing: the server's
# loss of the holder takes over (transmit off at once, the lease ended
# after the grace).

import contextlib
import signal
import threading

from ._pb import zesdr_pb2 as pb
from .report import report
from .requests import ZesdrError

CONTROL_RELEASE_WAIT = 30.0                    # Seconds a release, or a cancel, may take.
CONTROL_PLACE = "for the radio's lease, place {} in the line"   # A place, told under "Waiting".


@contextlib.contextmanager
def sigint_held():
    """Holds a Ctrl-C (SIGINT) back for the block and raises it as
    KeyboardInterrupt after it; in the main thread alone, where Python
    takes signals."""
    if threading.current_thread() is not threading.main_thread():
        yield
        return
    caught = []
    previous = signal.signal(signal.SIGINT, lambda *_: caught.append(True))
    try:
        yield
    finally:
        signal.signal(signal.SIGINT, previous)
    if caught:
        raise KeyboardInterrupt


def report_place(place):
    """The default report of a place in the lease's line, on standard
    error."""
    report("Waiting", CONTROL_PLACE.format(place))


class Lease:
    """The lease while it is held: its `epoch`, its `resume_id`, whether it
    was `resumed`, and the holder's requests."""

    def __init__(self, board, reply):
        """Takes the board and its AcquireControlReply."""
        self.board, self.epoch, self.resume_id, self.resumed = board, reply.epoch, reply.resume_id, reply.resumed

    def request(self, name, /, progress=None, **fields):
        """board.request() with the lease's epoch (ARCH-107)."""
        return self.board.request_with(name, fields, self.epoch, progress)


class Control:
    """board.control(): the lease as a context manager."""

    def __init__(self, board, wait, queued, resume):
        """Takes the board; `wait` False asks not to join the line;
        `queued(place)` gets each place, report_place by default; `resume`
        the resume id of a lease to resume, or None."""
        self.board, self.wait, self.queued, self.resume = board, wait, queued or report_place, resume
        self.lease = None

    def on_event(self, event):
        """Reports the place of an event of the acquire request."""
        if event.HasField("control") and event.control.HasField("queued"):
            self.queued(event.control.queued)

    def __enter__(self):
        """Asks for the lease and waits for its grant; returns the Lease.
        ZesdrError BUSY with wait False and the lease taken."""
        # The request, sent whole before a Ctrl-C is taken, its place
        # reported while it waits; a Ctrl-C then leaves the line.
        self.board.lease_end = 0
        acquire = pb.AcquireControlRequest(no_wait=not self.wait, resume_id=self.resume or b"")
        request_id = pending = None
        try:
            with sigint_held():
                request_id, pending = self.board.send("acquire_control", acquire, on_event=self.on_event)
            response = self.board.result(pending)
        except KeyboardInterrupt:
            if pending is not None:
                with sigint_held():
                    self.leave_line(request_id, pending)
            raise
        self.lease = Lease(self.board, response.acquire_control)
        return self.lease

    def leave_line(self, request_id, pending):
        """Cancels the acquire request `request_id` and waits for its
        answer; a grant that crossed the cancel is released."""
        response, _ = self.board.cancel(request_id, pending)
        if response is None:
            return                              # CANCELLED: the line left.
        self.lease = Lease(self.board, response.acquire_control)
        self.release()

    def release(self):
        """Releases the lease and waits for the reply. A lease that ended
        already, by an event or by the server's NOT_CONTROLLER, needs
        none."""
        if self.board.lease_end:
            return
        try:
            self.board.call("release_control", pb.ReleaseControlRequest(), epoch=self.lease.epoch,
                            timeout=CONTROL_RELEASE_WAIT)
        except ZesdrError as e:
            if e.code != "NOT_CONTROLLER":
                raise

    def __exit__(self, exc_type, exc, traceback):
        """Releases the lease on every way out, a Ctrl-C held back from
        the start. A release that fails raises after a normal end, and is
        noted on the exception that ended the block otherwise."""
        with sigint_held():
            try:
                self.release()
            except Exception as e:
                if exc is None:
                    raise
                exc.add_note(f"the lease's release failed: {e}")
        return False
