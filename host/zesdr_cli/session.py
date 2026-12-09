#
# session.py: the command line's session: the connection, the lease, the lines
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
#
# The session: one command, -i (the commands from standard input) or -s FILE
# (the commands in a file, stopping at the first failure). The connection is
# made when the first request needs it, through zesdr_client, from the address
# of --device, the settings files' [server] device, ZESDR_ADDRESS or the
# default (ARCH-101). A session of -i or -s
# holds the radio's lease for its whole run, so that commands build on each
# other; one command takes it only for a request of kind KIND_HOLDER, and gives
# it back after it (ARCH-108). A Ctrl-C while a request waits cancels it on the
# server (zesdr_client); typed on a terminal the session goes on, else it ends.
# On a terminal, lines are edited with readline, completed from the grammar and
# kept in a history, but never a line that holds the login's token.

import contextlib
import dataclasses
import errno
import os
import shlex
import socket
import ssl
import sys
from pathlib import Path

from zesdr_client import Board, Cancelled, PinError, ZesdrError
from zesdr_client._pb import zesdr_pb2 as pb
from zesdr_client.control import CONTROL_PLACE
from zesdr_client.radio import Radio
from zesdr_client.settings import set_up_radio
from zesdr_client.transport import TRANSPORT_KNOWN_BOARDS, TRANSPORT_PINS_DIR_MODE, Names
from zesdr_client.zesdr_constants import ZESDR_TOKEN_VARIABLE

from . import completion, grammar
from .render import fields_of

SESSION_CLIENT = "zesdr"                       # The name hello gives the board's log.
SESSION_CMD = "zesdr"                          # The cmd of a failure of no command.
SESSION_PROMPT = "zesdr> "
# How a message names what the user gave: the address's two ways beside
# ZESDR_ADDRESS, the option's and the settings file's, the key's option and
# the fingerprint's (zesdr_client.transport.Names).
SESSION_DEVICE_OPTION, SESSION_DEVICE_KEY = "--device", "[server] device"
SESSION_NAMES = Names(address=f"{SESSION_DEVICE_OPTION}, {SESSION_DEVICE_KEY} in a settings file (-c)",
                      source=SESSION_DEVICE_OPTION, key="--key", fingerprint="--fingerprint {}")
# The history, beside the client's pins, in their directory.
SESSION_HISTORY = TRANSPORT_KNOWN_BOARDS.parent / "history"
SESSION_HISTORY_LINES = 1000
SESSION_HISTORY_MODE = 0o600                   # Its lines are the user's alone.


class SessionEnd(Exception):
    """The session ends, with the exit status `status`."""

    def __init__(self, status):
        """Takes the exit status."""
        super().__init__(status)
        self.status = status


class Failure(Exception):
    """A failure of no command's request: its `res` and reason."""

    def __init__(self, res, reason):
        """Takes the negative errno and the reason."""
        super().__init__(reason)
        self.res = res


# What a request, or the session's start or end, may fail with, each
# written as a failure (failure_of); ConnectionError and TimeoutError are
# OSErrors.
SESSION_FAILURES = (Failure, ZesdrError, OSError, ValueError)


class Session:
    """The command line's session over its `options` (options.parser()'s)
    and `output` (render.Output)."""

    def __init__(self, options, output):
        """Takes the options and the output; nothing is connected yet."""
        self.options, self.output = options, output
        self.stack = contextlib.ExitStack()
        self.board = self.lease = None

    def __enter__(self):
        """The session, for a with block."""
        return self

    def __exit__(self, *exc):
        """Gives the lease back and closes the connection."""
        self.stack.close()
        return False

    def connect(self):
        """The board, connected and logged in when it first is needed.
        Failure naming the address, its source and the ways to give
        another (connection_res()'s res); or the pin's refusal, with how
        to accept it."""
        if self.board is not None:
            return self.board
        server = self.options.settings.server
        key = self.options.key or server.key
        names = SESSION_NAMES
        if not self.options.device and server.device:
            path, _ = self.options.settings.merged.where(("server", "device"))
            names = dataclasses.replace(SESSION_NAMES, source=f"{SESSION_DEVICE_KEY} in {path}")
        try:
            # The credential as zesdr-play takes it: --key, then [server]
            # key, then its token, then ZESDR_TOKEN, then the default key.
            board = Board.connect(self.options.device or server.device, key=key,
                                  token=None if key else server.token, fingerprint=self.options.fingerprint or server.fingerprint,
                                  client=SESSION_CLIENT, names=names)
        except PinError as e:
            raise Failure(-errno.EACCES, str(e)) from e
        except ZesdrError as e:
            raise Failure(e.res, f"the login was refused: {e.reason}") from e
        except ConnectionError as e:
            raise Failure(connection_res(e.__cause__ or e), str(e)) from e
        self.board = self.stack.enter_context(board)
        return board

    def hold(self):
        """Takes the radio's lease for the rest of the session, its place
        in the line told while it waits."""
        self.lease = self.stack.enter_context(self.connect().control(queued=self.queued))

    def queued(self, place):
        """Tells a place in the lease's line."""
        self.output.say("Waiting", CONTROL_PLACE.format(place))

    def progress(self, progress):
        """Shows a long request's Progress, and writes what it reports as
        it goes (its detail) as a line of its own."""
        self.output.progress(progress)
        detail = progress.WhichOneof("detail")
        if detail:
            self.output.log(detail, fields_of(getattr(progress, detail)))

    def request(self, name, fields):
        """The reply to the request `name` with `fields`: within the
        session's lease where it holds one, else in a lease of its own for
        a request of kind KIND_HOLDER (ARCH-108), else without."""
        board = self.connect()
        if self.lease is not None:
            return self.lease.request(name, progress=self.progress, **fields)
        field = board.requests.fields.get(name)
        if field is not None and field.GetOptions().Extensions[pb.kind] == pb.KIND_HOLDER:
            with board.control(queued=self.queued) as lease:
                return lease.request(name, progress=self.progress, **fields)
        return board.request(name, progress=self.progress, **fields)

    def run(self, words, line=None):
        """Runs the command of `words` and writes its reply or its failure
        (with `line`, its number in a script). True when it succeeded.
        KeyboardInterrupt goes on once its failure is written, or the
        reply that crossed its cancel; a lost connection ends the
        session."""
        try:
            declared, form, values = grammar.parse(words)
        except grammar.GrammarError as e:
            self.output.failure(e.cmd, -errno.EINVAL, str(e), line)
            return False
        cmd = declared.name
        try:
            if form.request is None:
                fields = form.run(self, values)
            else:
                reply = self.request(form.request, form.build(values) if form.build else values)
                fields = form.after(values, reply) if form.after else fields_of(reply)
        except Cancelled as e:
            # The server's answer to the cancel: what the request left, or
            # its reply when it answered before the cancel reached it.
            self.output.done()
            if e.reply is not None:
                self.output.reply(cmd, fields_of(e.reply))
            else:
                self.output.failure(cmd, e.error.res, f"cancelled by Ctrl-C: {e.error.reason}", line)
            raise
        except KeyboardInterrupt:
            self.output.failure(cmd, -errno.ECANCELED, "cancelled by Ctrl-C", line)
            raise
        except ConnectionError as e:
            self.output.failure(cmd, *failure_of(e), line)
            raise SessionEnd(1) from e
        except SESSION_FAILURES as e:
            self.output.failure(cmd, *failure_of(e), line)
            return False
        finally:
            self.output.done()
        if fields is not None:
            self.output.reply(cmd, fields)
        return True

    def run_line(self, text, line=None):
        """Runs a line's command; a blank line, or one that holds only a
        comment, does nothing. True unless it failed."""
        try:
            words = shlex.split(text, comments=True)
        except ValueError as e:
            self.output.failure((text.split() or [SESSION_CMD])[0], -errno.EINVAL, str(e), line)
            return False
        return self.run(words, line) if words else True

    def end(self):
        """Ends the session at once (quit), with exit status 0."""
        raise SessionEnd(0)


def connection_res(cause):
    """The negative errno of a connection that failed by `cause`: a name
    that does not resolve -EHOSTUNREACH (getaddrinfo's own codes are no
    errno), a refused TLS -EPROTO, a time-out -ETIMEDOUT, an OSError its
    errno; anything else (a handshake, a version the server does not
    speak) -EPROTO. The address itself is checked at the start."""
    if isinstance(cause, socket.gaierror):
        return -errno.EHOSTUNREACH
    if isinstance(cause, ssl.SSLError):
        return -errno.EPROTO
    if isinstance(cause, OSError) and cause.errno and cause.errno > 0:
        return -cause.errno
    if isinstance(cause, TimeoutError):
        return -errno.ETIMEDOUT
    return -errno.EPROTO


def failure_of(e):
    """(res, reason) of the failure `e`, one of SESSION_FAILURES: a
    server's error its own res, a lost connection -ECONNRESET, a time-out
    -ETIMEDOUT, a file's error its errno (and its reason alone where it
    names no file: load_key()'s), a refused value -EINVAL."""
    if isinstance(e, ZesdrError):
        return e.res, e.reason
    if isinstance(e, Failure):
        return e.res, str(e)
    if isinstance(e, ConnectionError):
        return -errno.ECONNRESET, f"the connection ended: {e}"
    if isinstance(e, TimeoutError):
        return -errno.ETIMEDOUT, str(e)
    if isinstance(e, OSError):
        # One made with its own reason and no file name says just that.
        reason = e.strerror if e.strerror and e.filename is None and e.errno else str(e)
        return -(e.errno or errno.EIO), reason
    return -errno.EINVAL, str(e)


def in_session(options, output, body, hold, set_up=True):
    """`body(session)`'s exit status in a session, the lease taken first
    with `hold`, or with `set_up` when the settings files give [radio],
    which sets the radio up before the body (ARCH-121). A failure of the session's
    start or end (the connection, the login, the lease's line, the
    radio's set-up, its release) is written as the failure of no
    command, with status 1; quit's end is SessionEnd's."""
    radio = options.settings.radio if set_up else None
    try:
        with Session(options, output) as session:
            if hold or radio and radio.given:
                session.hold()
            if radio and radio.given:
                output.say("Radio", set_up_radio(Radio(session.board, lease=session.lease), radio) + ", set up")
            return body(session)
    except SessionEnd as e:
        return e.status
    except SESSION_FAILURES as e:
        output.failure(SESSION_CMD, *failure_of(e))
        return 1


def one(options, output, words):
    """One command: its exit status, 0 when it succeeded, else 1. help,
    which needs no board, sets no radio up."""
    return in_session(options, output, lambda session: 0 if session.run(words) else 1, hold=False,
                      set_up=words[:1] != ["help"])


def script(options, output, path):
    """-s FILE: the lease held, the file's commands in turn, stopping at
    the first failure. Its exit status."""
    try:
        lines = Path(path).read_text().splitlines()
    except (OSError, UnicodeDecodeError) as e:
        output.failure(SESSION_CMD, -(getattr(e, "errno", None) or errno.EINVAL), f"{path}: {e}")
        return 1

    def body(session):
        """The script's lines in turn, up to the first failure."""
        for number, text in enumerate(lines, 1):
            if not session.run_line(text, number):
                return 1
        return 0

    return in_session(options, output, body, hold=True)


def interactive(options, output):
    """-i: the lease held, the commands of standard input in turn, typed
    on a terminal or read from a pipe, until quit or its end. A failure
    does not end it; a Ctrl-C ends it unless typed on a terminal. Its
    exit status."""
    terminal = sys.stdin.isatty() and sys.stdout.isatty()

    def body(session):
        """The input's lines in turn."""
        source = contextlib.closing(edited(session)) if terminal else contextlib.nullcontext(sys.stdin)
        with source as lines:
            for text in lines:
                try:
                    session.run_line(text)
                except KeyboardInterrupt:
                    if not terminal:
                        raise
        return 0

    return in_session(options, output, body, hold=True)


def edited(session):
    """The lines typed on the terminal, edited with readline, completed
    from the grammar, and kept in the history, which a line that holds
    the login's token never enters. A Ctrl-C drops the line being typed;
    end of input (Ctrl-D) ends them. Closed, it appends the session's
    lines to the history's file; a file that cannot be read or written
    raises OSError."""
    import readline

    # The history, the user's alone, also where it was made before, and
    # the completion.
    readline.set_auto_history(False)
    readline.set_history_length(SESSION_HISTORY_LINES)
    SESSION_HISTORY.parent.mkdir(mode=TRANSPORT_PINS_DIR_MODE, parents=True, exist_ok=True)
    os.close(os.open(SESSION_HISTORY, os.O_WRONLY | os.O_CREAT, SESSION_HISTORY_MODE))
    os.chmod(SESSION_HISTORY, SESSION_HISTORY_MODE)
    readline.read_history_file(SESSION_HISTORY)
    readline.set_completer_delims(" \t\n")
    readline.set_completer(completion.Completer(readline))
    readline.parse_and_bind("tab: complete")
    token, added = os.environ.get(ZESDR_TOKEN_VARIABLE), 0

    # The lines, each kept before it runs.
    try:
        while True:
            # Ctrl-C and Ctrl-D end the prompt's line on standard error,
            # a person's output.
            try:
                text = input(SESSION_PROMPT)
            except KeyboardInterrupt:
                print(file=sys.stderr)
                continue
            except EOFError:
                print(file=sys.stderr)
                return
            if text.strip() and not (token and token in text):
                readline.add_history(text)
                added += 1
            yield text
    finally:
        readline.append_history_file(min(added, SESSION_HISTORY_LINES), SESSION_HISTORY)
