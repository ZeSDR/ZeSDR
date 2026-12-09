#
# board.py: a connection to the radio server, logged in, its requests by name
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
# The board: Board.connect opens a transport, says hello, logs
# in with the Ed25519 key's challenge where the transport needs it
# (ARCH-105), or with a bearer token (ARCH-106), and says hello again for
# the server's descriptors. A reader thread of the board's own takes every
# message as it arrives (ARCH-107, ARCH-114): a reply to the request that
# waits for it, an event of a request to that request's callable, an
# event of none to board.events. Requests come from any thread; each has
# an id of its own. A Ctrl-C while a request waits cancels it on the
# server before it goes on (REQ-HOST-005).

import errno
import getpass
import itertools
import os
import queue
import sys
import threading
from pathlib import Path

from cryptography.exceptions import UnsupportedAlgorithm
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from google.protobuf.message import DecodeError

from ._pb import zesdr_pb2 as pb
from .control import CONTROL_RELEASE_WAIT, Control, sigint_held
from .requests import Cancelled, Requests, ZesdrError
from .transport import TRANSPORT_SUBPROTOCOL, Names, open_transport
from .zesdr_constants import ZESDR_LOGIN_MESSAGE_SIZE, ZESDR_MESSAGE_SIZE, ZESDR_TOKEN_VARIABLE

BOARD_KEY = Path.home() / ".ssh/id_ed25519"   # The login's key by default.
BOARD_CLIENT = "zesdr_client"                  # The name hello gives the board's log.
# The protocol's version, the number of its package's name ("zesdr.v1").
BOARD_API_VERSION = int(TRANSPORT_SUBPROTOCOL.rpartition(".v")[2])
# What a key's login signs in front of the nonce (ARCH-105, the .proto's
# KeyLogin): "zesdr.v1 login" and a zero byte.
BOARD_LOGIN_CONTEXT = f"{TRANSPORT_SUBPROTOCOL} login".encode() + b"\0"
BOARD_EVENTS_QUEUED = 256                      # Events of no request kept for the program.
BOARD_NONCE_SIZE = 32                          # A login's nonce (ARCH-105).
BOARD_KEY_PRIVATE_BITS = 0o077                 # A key file's mode bits OpenSSH refuses too.
# A key file not there: the ways to a login (ARCH-104, ARCH-106).
BOARD_NO_KEY = ("no key file {path}: make one (ssh-keygen -t ed25519 -f {path}) and grant it on the board "
                "(ssh zesdr@BOARD 'sudo zesdr-credential key add' < {path}.pub), name another with {key}, "
                "or log in with a token in " + ZESDR_TOKEN_VARIABLE)


def ask_passphrase(path):
    """The passphrase of the key file `path`, asked on the terminal, never
    taken from an argument or a variable. ValueError when standard input
    is no terminal to ask on."""
    if not sys.stdin.isatty():
        raise ValueError(f"{path} has a passphrase, and no terminal asks for it")
    return getpass.getpass(f"Passphrase for {path}: ").encode()


def read_key(path, data, password):
    """The private key of the OpenSSH key file `path`'s bytes `data`,
    decrypted with `password` (None for none). TypeError when it has a
    passphrase and none was given; ValueError, naming the file, for one
    that holds no OpenSSH private key, a wrong passphrase, or a kind
    cryptography lacks."""
    try:
        return serialization.load_ssh_private_key(data, password=password)
    except UnsupportedAlgorithm as e:
        raise ValueError(f"{path} holds a kind of key the client cannot read: {e}") from e
    except ValueError as e:
        raise ValueError(f"{path} is no OpenSSH private key, or its passphrase is wrong: {e}") from e


def load_key(path, names=Names()):
    """The Ed25519 private key of the OpenSSH key file `path`, decrypted
    with the passphrase ask_passphrase() asks for when it has one (bcrypt,
    through cryptography). FileNotFoundError, naming the ways to a login
    (BOARD_NO_KEY, another key named as the caller's `names` say), for a
    file not there; ValueError, naming the file, for a file others may
    read (as OpenSSH refuses one), one read_key() refuses, a passphrase
    that cannot be asked, or a key of another kind."""
    # The file, there and readable by its owner alone.
    path = Path(path).expanduser()
    try:
        mode = path.stat().st_mode
    except FileNotFoundError:
        raise FileNotFoundError(errno.ENOENT, BOARD_NO_KEY.format(path=path, key=names.key)) from None
    if mode & BOARD_KEY_PRIVATE_BITS:
        raise ValueError(f"{path} may be read by others: chmod 600 {path}")

    # The key, decrypted where it has a passphrase.
    data = path.read_bytes()
    try:
        key = read_key(path, data, None)
    except TypeError:
        key = read_key(path, data, ask_passphrase(path))

    # Of the one kind the login takes.
    if not isinstance(key, Ed25519PrivateKey):
        raise ValueError(f"{path} holds no Ed25519 key; name one with {names.key}")
    return key


class _Pending:
    """A request under way: its reply, or the error that ended its
    connection, and the callable its events go to."""

    def __init__(self, on_event):
        """Takes the callable for the request's events, or None."""
        self.on_event = on_event
        self.done = threading.Event()
        self.response = self.error = None

    def finish(self, response=None, error=None):
        """Hands over the reply, or the connection's error."""
        self.response, self.error = response, error
        self.done.set()

    def wait(self, timeout=None):
        """The Response, once it is in; TimeoutError after `timeout`
        seconds (None: no limit), the connection's error at its end."""
        if not self.done.wait(timeout):
            raise TimeoutError(f"no reply within {timeout} s")
        if self.error:
            raise self.error
        return self.response


class Board:
    """A logged-in connection to the radio server. Made by
    Board.connect; closed by close() or the end of a with block."""

    def __init__(self, transport, client):
        """Takes an open `transport` and starts the reader; `client` is
        the name hello gives. Board.connect is the way to make one."""
        self.transport, self.client = transport, client
        self.peer = transport.peer
        self.hello = self.requests = None
        self.events = queue.Queue(BOARD_EVENTS_QUEUED)
        self.events_dropped = 0
        self.lease_end = 0                      # The holder's last ControlEvent.ended.
        self.logged_in = False
        self.ids = itertools.count(1)
        self.pending = {}
        self.lock = threading.Lock()            # The pending requests and the end.
        self.sending = threading.Lock()
        self.ended = None                       # The connection's end, once it came.
        self.reader = threading.Thread(target=self.read, name="zesdr-reader", daemon=True)
        self.reader.start()

    @classmethod
    def connect(cls, address=None, *, key=None, token=None, known_boards=None, fingerprint=None,
                client=BOARD_CLIENT, names=Names()):
        """Connects to the server at `address` (ARCH-101's order), logs
        in and returns the board. `key`: the OpenSSH Ed25519 key file, a
        ~ at its start the home directory, BOARD_KEY by default; `token`:
        a bearer token, as zesdr-credential token mint printed it, which
        logs in in place of the key; without either, ZESDR_TOKEN's in
        place of BOARD_KEY (ARCH-101's order: what is given before the
        environment, ARCH-106); `known_boards`: the pins' file; `fingerprint`: the
        fingerprint (hex) a board not pinned yet is pinned by, as the user
        read it on the board's console or over SSH; `names`, how a message
        names to the user what was given (transport.Names: a program's
        options, `--device`, `--key`). ConnectionError, PinError,
        ZesdrError for a refused login, FileNotFoundError for a key file
        not there, ValueError for an unusable key."""
        if key is None and token is None:
            token = os.environ.get(ZESDR_TOKEN_VARIABLE) or None
        board = cls(open_transport(address, known_boards, fingerprint, names), client)
        try:
            board.log_in(key or BOARD_KEY, token, names)
        except BaseException:
            board.close()
            raise
        return board

    def log_in(self, key_path, token, names=Names()):
        """hello, the login where the connection needs one, by `token`
        when it is given, else by the key of `key_path` (load_key(), its
        refusal in the caller's `names`), and hello again with the
        server's descriptors."""
        # The first hello: logged in already on the Unix socket.
        hello = pb.HelloRequest(api_version=BOARD_API_VERSION, client=self.client, descriptors=True)
        reply = self.call("hello", hello).hello
        if reply.api_version != BOARD_API_VERSION:
            raise ConnectionError(f"the server speaks version {reply.api_version}, not {BOARD_API_VERSION}")

        # The login: the token as it is (ARCH-106), or the challenge, the
        # nonce, the pinned certificate and the subprotocol signed with the
        # key (ARCH-105).
        if reply.credential == pb.CREDENTIAL_NONE:
            if self.transport.certificate is None:
                raise ConnectionError("the Unix socket's server asks for a login")
            if len(reply.nonce) != BOARD_NONCE_SIZE:
                raise ConnectionError(f"a nonce of {len(reply.nonce)} bytes, not {BOARD_NONCE_SIZE}")
            self.call("login", pb.LoginRequest(token=token) if token else self.key_login(key_path, reply.nonce, names))
            self.logged_in = True
            reply = self.call("hello", hello).hello

        # The full hello: the board, its capabilities, its descriptors.
        self.logged_in = True
        self.hello, self.requests = reply, Requests(reply.descriptors)

    def key_login(self, key_path, nonce, names):
        """The LoginRequest of the key of `key_path` (load_key() with
        `names`): its raw public key and its signature over the login's
        context, `nonce`, the pinned certificate's SHA-256 and the
        subprotocol (ARCH-105)."""
        key = load_key(key_path, names)
        raw = key.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
        signed = BOARD_LOGIN_CONTEXT + nonce + self.transport.certificate + self.transport.subprotocol.encode()
        return pb.LoginRequest(key=pb.KeyLogin(public_key=raw, signature=key.sign(signed)))

    def request(self, name, /, progress=None, **fields):
        """Sends the request `name` (its field of ClientMessage.request)
        with `fields`, built from the server's descriptors, and returns
        its reply. `progress` gets the request's Progress events, on the
        reader's thread. ZesdrError for an error reply, ValueError for a
        name or fields the server's messages refuse. A Ctrl-C while it
        waits cancels it on the server: Cancelled, a KeyboardInterrupt,
        once the server has answered, with its answer."""
        return self.request_with(name, fields, 0, progress)

    def request_with(self, name, fields, epoch, progress=None):
        """request(), with the lease's `epoch` (0 for none)."""
        def on_event(event):
            """Hands a Progress event of the request to `progress`."""
            if progress and event.HasField("progress"):
                progress(event.progress)

        # The request, sent whole before a Ctrl-C is taken; a Ctrl-C while
        # it waits cancels it, and the server's answer goes on with it.
        request_id = pending = None
        try:
            with sigint_held():
                request_id, pending = self.submit(
                    lambda new_id: self.requests.encode(new_id, epoch, name, fields), on_event)
            response = self.result(pending)
        except KeyboardInterrupt:
            if pending is None:
                raise
            with sigint_held():
                response, error = self.cancel(request_id, pending)
            raise Cancelled(error, response and self.requests.reply(response, name)) from None
        return self.requests.reply(response, name)

    def cancel(self, request_id, pending):
        """Cancels the request `request_id` under way and waits for its
        answer, `pending`'s: (None, the ZesdrError it was answered with,
        CANCELLED once cancelled), or (the Response it got before the
        cancel reached it, None)."""
        self.call("cancel", pb.CancelRequest(request_id=request_id), timeout=CONTROL_RELEASE_WAIT)
        try:
            return self.result(pending, CONTROL_RELEASE_WAIT), None
        except ZesdrError as e:
            return None, e

    def control(self, wait=True, queued=None, resume=None):
        """The lease as a context manager (control.Control): entered, it
        waits for the grant, `queued(place)` called with each place in
        the line; `wait=False` raises ZesdrError BUSY when the lease is
        held; `resume`, the resume_id of a lease this credential lost
        within its grace, resumes it (ARCH-107). It returns the
        control.Lease, whose requests carry the epoch."""
        return Control(self, wait, queued, resume)

    def call(self, name, message, epoch=0, on_event=None, timeout=None):
        """Sends the session's request `name` with `message`, a message
        of the generated ones, and returns its Response; ZesdrError for an
        error reply, ConnectionError for a reply of another kind."""
        response = self.result(self.send(name, message, epoch, on_event)[1], timeout)
        if response.WhichOneof("reply") != name:
            raise ConnectionError(f"{name} answered with {response.WhichOneof('reply')}")
        return response

    def send(self, name, message, epoch=0, on_event=None):
        """Sends the session's request `name` with `message` and returns
        (its id, its _Pending)."""
        return self.submit(lambda request_id: pb.ClientMessage(
            id=request_id, epoch=epoch, **{name: message}).SerializeToString(), on_event)

    def submit(self, encode, on_event=None):
        """Sends the message `encode(id)` makes for a new id, its reply
        and events awaited; returns (the id, its _Pending). ValueError for
        a message longer than the protocol takes (ARCH-114), unsent."""
        # A new id, awaited before it is sent, so that no reply is missed.
        with self.lock:
            if self.ended:
                raise ConnectionError(str(self.ended))
            request_id, pending = next(self.ids), _Pending(on_event)
            self.pending[request_id] = pending

        # The message, within the size the connection takes, sent whole.
        try:
            data = encode(request_id)
            limit = ZESDR_MESSAGE_SIZE if self.logged_in else ZESDR_LOGIN_MESSAGE_SIZE
            if len(data) > limit:
                raise ValueError(f"a request of {len(data)} bytes, more than the {limit} the server takes")
            with self.sending:
                self.transport.send(data)
        except BaseException:
            with self.lock:
                self.pending.pop(request_id, None)
            raise
        return request_id, pending

    @staticmethod
    def result(pending, timeout=None):
        """The Response `pending` gets; ZesdrError for an error reply."""
        response = pending.wait(timeout)
        if response.HasField("error"):
            raise ZesdrError(response.error)
        return response

    def read(self):
        """The reader: takes each message as it arrives until the
        connection ends, then closes the transport, so that no heartbeat
        keeps a dead connection, and its lease, alive, and ends every
        request still waiting. A frame or a message the protocol does not
        allow ends the connection as well."""
        try:
            while True:
                self.dispatch(pb.ServerMessage.FromString(self.transport.recv()))
        except ConnectionError as e:
            ended = e
        except DecodeError as e:
            ended = ConnectionError(f"a message that does not decode: {e}")
        except Exception as e:
            ended = ConnectionError(f"the reader failed: {e!r}")
        finally:
            self.transport.close()
        with self.lock:
            self.ended, waiting, self.pending = ended, list(self.pending.values()), {}
        for pending in waiting:
            pending.finish(error=ended)

    def dispatch(self, message):
        """Hands `message` over: a reply to its request, an event of a
        request to that request's callable, an event of none to events."""
        # A reply ends its request; a message of no kind the client
        # knows is dropped.
        kind = message.WhichOneof("message")
        if kind is None:
            return
        if kind == "response":
            with self.lock:
                pending = self.pending.pop(message.id, None)
            if pending:
                pending.finish(message.response)
            return

        # An event of a request goes to its callable, if it has one; a
        # callable that fails ends its own request with its exception.
        event = message.event
        if message.id:
            with self.lock:
                pending = self.pending.get(message.id)
            if pending and pending.on_event:
                try:
                    pending.on_event(event)
                except Exception as e:
                    with self.lock:
                        self.pending.pop(message.id, None)
                    pending.finish(error=e)
            return

        # An event of none: the lease's end noted for the lease (control),
        # then queued for the program, dropped when the queue is full.
        if event.HasField("control") and event.control.HasField("ended"):
            self.lease_end = event.control.ended
        try:
            self.events.put_nowait(event)
        except queue.Full:
            self.events_dropped += 1

    def close(self):
        """Closes the connection and waits for the reader; a request still
        waiting raises ConnectionError."""
        self.transport.close()
        self.reader.join()

    def __enter__(self):
        """The board, for a with block."""
        return self

    def __exit__(self, *exc):
        """Closes the board at the with block's end."""
        self.close()
        return False
