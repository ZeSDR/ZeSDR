#
# transport.py: the radio server's two transports, its address and its pins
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
# How the client reaches the server: the address, taken from the
# argument, ZESDR_ADDRESS or the default (ARCH-101); the TLS WebSocket,
# TLS 1.3 alone, its certificate compared with the board's pin before any
# message (ARCH-110, REQ-NET-011); the board's Unix socket with its frames
# and its heartbeat (the protocol's page). Each transport sends and
# receives one message at a time as bytes, and ends a blocked receive when
# it is closed; neither knows what a message holds.

import contextlib
import hashlib
import os
import re
import socket
import ssl
import struct
import threading
from dataclasses import dataclass
from pathlib import Path

from websockets.exceptions import ConnectionClosed, InvalidHandshake
from websockets.sync.client import connect

from ._pb import zesdr_pb2 as pb
from .zesdr_constants import (ZESDR_ADDRESS_VARIABLE, ZESDR_CONFIG_DIRECTORY, ZESDR_FINGERPRINT_DIGITS, ZESDR_PINS_FILE, ZESDR_DEFAULT_ADDRESS, ZESDR_DEFAULT_SERVER_ADDRESS,
                              ZESDR_DEFAULT_SOCKET, ZESDR_HEARTBEAT_INTERVAL_MS, ZESDR_HOLDER_LOST_MS,
                              ZESDR_MESSAGE_SIZE)

# The protocol's subprotocol, its package in the .proto ("zesdr.v1"), so
# that its name and version are written once.
TRANSPORT_SUBPROTOCOL = pb.DESCRIPTOR.package
# A bare host's port, the server's default (ARCH-101).
TRANSPORT_TLS_PORT = int(ZESDR_DEFAULT_SERVER_ADDRESS.rpartition(":")[2])
TRANSPORT_PATH = "/api"                        # The WebSocket's path on the board.
TRANSPORT_HEARTBEAT = ZESDR_HEARTBEAT_INTERVAL_MS / 1000
TRANSPORT_LOST = ZESDR_HOLDER_LOST_MS / 1000   # A pong not come within it ends the connection.
TRANSPORT_OPEN_TIMEOUT = 10.0                  # Seconds for the TCP, TLS and WebSocket handshakes.
TRANSPORT_FRAME = struct.Struct("<I")          # A Unix socket frame's length, LSB first (FMT-002).
# The pins' file, its default place, its modes and a pin's form (ARCH-110).
TRANSPORT_KNOWN_BOARDS = Path.home() / ZESDR_CONFIG_DIRECTORY / ZESDR_PINS_FILE
TRANSPORT_PINS_MODE = 0o644
TRANSPORT_PINS_DIR_MODE = 0o700
TRANSPORT_FINGERPRINT = re.compile(f"[0-9a-f]{{{ZESDR_FINGERPRINT_DIGITS}}}")
TRANSPORT_FROM_ARGUMENT = "the argument"       # Where an address given as the argument came from.
TRANSPORT_PIN_HINT = ("check it against the board's console, or over SSH: "
                      "ssh zesdr@BOARD sudo zesdr-credential fingerprint")


@dataclass(frozen=True)
class Names:
    """How a message names to its user what the caller gave: `address`,
    the ways to give another address beside ZESDR_ADDRESS; `source`, where
    the address given came from; `key`, how another key is named;
    `fingerprint`, how a fingerprint is given, {} its value. A program
    gives its own options' names (`--device`); a Python caller's are the
    keyword arguments of Board.connect, the defaults."""
    address: str = "Board.connect's address"
    source: str = TRANSPORT_FROM_ARGUMENT
    key: str = "key="
    fingerprint: str = 'fingerprint="{}"'


class PinError(Exception):
    """The board's certificate is not the one pinned for its address, or
    none is pinned and the one shown is not the one accepted, or the pins'
    file is damaged (ARCH-110). `name` is the board's HOST:PORT,
    `fingerprint` the certificate's SHA-256 it showed (lower-case hex, None
    for a damaged file), `path` the pins' file, `pinned` the pin it
    differs from (else None)."""

    def __init__(self, message, name, fingerprint, path, pinned=None):
        """Takes the message and the facts it states."""
        super().__init__(message)
        self.name, self.fingerprint, self.path, self.pinned = name, fingerprint, path, pinned


def resolve(address=None):
    """The server's address by ARCH-101's order: `address`, else
    ZESDR_ADDRESS, else the board's Unix socket where it exists, else
    localhost:443. Returns (address, where it came from)."""
    if address:
        return address, TRANSPORT_FROM_ARGUMENT
    if os.environ.get(ZESDR_ADDRESS_VARIABLE):
        return os.environ[ZESDR_ADDRESS_VARIABLE], ZESDR_ADDRESS_VARIABLE
    if os.path.exists(ZESDR_DEFAULT_SOCKET):
        return ZESDR_DEFAULT_SOCKET, "the default"
    return ZESDR_DEFAULT_ADDRESS, "the default"


def host_port(address):
    """(host, port) of a TLS address: HOST:PORT, or a bare HOST on port
    443; an IPv6 host in brackets, with or without a port. ValueError for
    a port that is no number from 1 to 65535."""
    # A bare host: no colon, an IPv6 address without brackets, or one in
    # brackets without a port.
    host, colon, port = address.rpartition(":")
    if not colon or address.endswith("]") or (":" in host and not host.startswith("[")):
        return address.strip("[]"), TRANSPORT_TLS_PORT
    # HOST:PORT, the port checked at its ends.
    if not port.isdigit() or not 1 <= int(port) <= 0xFFFF:
        raise ValueError(f"{address}: the port is no number from 1 to 65535")
    return host.strip("[]"), int(port)


def check_address(address):
    """`address` as an address of the server: a Unix socket's path (with
    a /), or a TLS address host_port() takes. ValueError, naming it,
    for one that is neither, before anything connects."""
    if "/" not in address:
        if not address:
            raise ValueError("an empty address")
        host_port(address)
    return address


def check_fingerprint(text):
    """`text` as a certificate's fingerprint, its SHA-256 in hex, either
    case. ValueError for anything else, saying what the value takes, for
    the caller to prefix with its name."""
    if not TRANSPORT_FINGERPRINT.fullmatch(text.lower()):
        raise ValueError(f"takes the certificate's SHA-256, {ZESDR_FINGERPRINT_DIGITS} hex digits, as the "
                         f"board's console prints it")
    return text


def open_transport(address=None, known_boards=None, fingerprint=None, names=Names()):
    """The transport to the server at `address` (resolve()'s order): the
    Unix socket for a path with a /, else the TLS WebSocket, its
    certificate checked against `known_boards` (TRANSPORT_KNOWN_BOARDS by
    default), a new pin taken only for the certificate whose SHA-256 is
    `fingerprint`. ConnectionError names the address, its source and how
    to give another, in the caller's `names` (Names), its cause the
    error that refused it; PinError a refused certificate or a damaged
    pins' file."""
    address, source = resolve(address)
    if source == TRANSPORT_FROM_ARGUMENT:
        source = names.source
    try:
        if "/" in address:
            return UnixTransport(address)
        host, port = host_port(address)
        return WebSocketTransport(host, port, Path(known_boards or TRANSPORT_KNOWN_BOARDS), fingerprint, names)
    except (OSError, ValueError, InvalidHandshake) as e:
        raise ConnectionError(f"cannot reach the radio server at {address} ({source}): {e}; another address "
                              f"is given as {names.address} or in {ZESDR_ADDRESS_VARIABLE}") from e


def pin_name(host, port):
    """The board's name in the pins' file: HOST:PORT, the host in lower
    case and an IPv6 host in brackets, so that one board has one name."""
    host = host.lower()
    return f"[{host}]:{port}" if ":" in host else f"{host}:{port}"


def read_pin(path, name):
    """The pin of `name` in the pins' file `path`, None for none. PinError
    for a file that cannot be read as text, or a line that names the
    board but is not exactly the name and 64 lower-case hex digits."""
    # The file, as text; none is no pin.
    try:
        lines = path.read_text().splitlines() if path.exists() else []
    except (OSError, UnicodeDecodeError) as e:
        raise PinError(f"the pins' file {path} cannot be read: {e}", name, None, path) from e

    # The first line that names the board, comments skipped.
    for number, line in enumerate(lines, 1):
        words = line.split()
        if line.startswith("#") or not words or words[0] != name:
            continue
        if len(words) != 2 or not TRANSPORT_FINGERPRINT.fullmatch(words[1]):
            raise PinError(f"{path}, line {number}, is damaged: mend it, or delete it to pin {name} again",
                           name, None, path)
        return words[1]
    return None


def check_pin(path, name, fingerprint, given, names=Names()):
    """Compares the certificate's `fingerprint` (lower-case hex) with the
    pin of `name` (pin_name) in the pins' file `path`, and with `given`
    (the caller's `fingerprint`), which, given, must be the certificate's
    whether a pin exists or not. With no pin, and `given` the same
    fingerprint, appends one in a single write, the file and its directory
    made where missing; the first use never takes a certificate other than
    the one the user checked. PinError otherwise, telling how to give the
    fingerprint in the caller's `names` (Names)."""
    # The board's pin, the same or another; a fingerprint given that is
    # not the certificate's refused even where the pin holds.
    pinned = read_pin(path, name)
    if pinned == fingerprint:
        if given is None or given.lower() == fingerprint:
            return
        raise PinError(f"{name}'s certificate is {fingerprint}, as pinned in {path}, not {given} as given: "
                       f"{TRANSPORT_PIN_HINT}", name, fingerprint, path, pinned)
    if pinned:
        raise PinError(f"{name}'s certificate is {fingerprint}, not {pinned} as pinned in {path}: another "
                       f"machine answers, or the board's certificate changed; {TRANSPORT_PIN_HINT}",
                       name, fingerprint, path, pinned)

    # No pin: taken only for the fingerprint the caller checked. One
    # given that is not the certificate's gets the check alone, and no
    # value to copy: the user checked another.
    if given is not None and given.lower() != fingerprint:
        raise PinError(f"{name} is not pinned in {path}; its certificate is {fingerprint}, not {given} as "
                       f"given: {TRANSPORT_PIN_HINT}", name, fingerprint, path)
    if given is None:
        raise PinError(f"{name} is not pinned in {path}; its certificate is {fingerprint}: "
                       f"{TRANSPORT_PIN_HINT}, then give it with {names.fingerprint.format(fingerprint)}",
                       name, fingerprint, path)
    path.parent.mkdir(mode=TRANSPORT_PINS_DIR_MODE, parents=True, exist_ok=True)
    fd = os.open(path, os.O_WRONLY | os.O_APPEND | os.O_CREAT, TRANSPORT_PINS_MODE)
    try:
        os.write(fd, f"{name} {fingerprint}\n".encode())
    finally:
        os.close(fd)


class WebSocketTransport:
    """The TLS WebSocket on the board's /api, subprotocol zesdr.v1: one
    binary message a protocol message. websockets' own thread answers the
    server's pings and pings it every heartbeat, and ends the connection
    when a pong is late (ARCH-107). `certificate` is the SHA-256 of the
    pinned certificate's DER, `peer` the board's IP address."""

    def __init__(self, host, port, known_boards, fingerprint, names=Names()):
        """Connects to `host`:`port` with TLS 1.3 and checks the
        certificate against `known_boards` (check_pin, its refusal in the
        caller's `names`) before anything but the upgrade request is
        sent."""
        # TLS 1.3 alone, HTTP/1.1, no chain or name: the pin stands in
        # for them (ARCH-110).
        context = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
        context.minimum_version = ssl.TLSVersion.TLSv1_3
        context.check_hostname, context.verify_mode = False, ssl.CERT_NONE
        context.set_alpn_protocols(["http/1.1"])
        # The connection, kept open as websockets' context until close().
        url_host = f"[{host}]" if ":" in host else host
        self.context = contextlib.ExitStack()
        self.ws = self.context.enter_context(connect(
            f"wss://{url_host}:{port}{TRANSPORT_PATH}", ssl=context, subprotocols=[TRANSPORT_SUBPROTOCOL],
            compression=None, max_size=ZESDR_MESSAGE_SIZE, open_timeout=TRANSPORT_OPEN_TIMEOUT,
            ping_interval=TRANSPORT_HEARTBEAT, ping_timeout=TRANSPORT_LOST, legacy=False))

        # The subprotocol agreed and the certificate pinned, or nothing.
        try:
            if self.ws.subprotocol != TRANSPORT_SUBPROTOCOL:
                raise ConnectionError(f"the server agreed to no {TRANSPORT_SUBPROTOCOL}")
            self.certificate = hashlib.sha256(self.ws.socket.getpeercert(binary_form=True)).digest()
            check_pin(known_boards, pin_name(host, port), self.certificate.hex(), fingerprint, names)
            self.peer = self.ws.socket.getpeername()[0]
        except BaseException:
            self.context.close()
            raise
        self.subprotocol = TRANSPORT_SUBPROTOCOL

    def send(self, data):
        """Sends one message, `data`; ConnectionError once closed."""
        try:
            self.ws.send(data)
        except ConnectionClosed as e:
            raise ConnectionError(f"the connection ended: {e}") from e

    def recv(self):
        """The next message's bytes; ConnectionError at the connection's
        end or on a text message, which the binary subprotocol has none
        of."""
        try:
            data = self.ws.recv()
        except ConnectionClosed as e:
            raise ConnectionError(f"the connection ended: {e}") from e
        if not isinstance(data, bytes):
            raise ConnectionError("a text message on the binary subprotocol")
        return data

    def close(self):
        """Closes the connection and waits for websockets' threads."""
        self.context.close()


class UnixTransport:
    """The board's Unix socket: each message a frame, its length as 32
    bits, least significant byte first, then its bytes; an empty frame
    every heartbeat, from a thread of its own (ARCH-107). Logged in by the
    kernel: no certificate, no peer address."""

    certificate = None
    peer = None
    subprotocol = None

    def __init__(self, path):
        """Connects to the socket at `path` and starts the heartbeat."""
        self.sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        try:
            self.sock.connect(path)
        except OSError:
            self.sock.close()
            raise
        self.sending = threading.Lock()
        self.closed = threading.Event()
        self.beating = threading.Thread(target=self.beat, name="zesdr-heartbeat", daemon=True)
        self.beating.start()

    def beat(self):
        """Sends the empty frame every heartbeat until the transport is
        closed or a send fails."""
        while not self.closed.wait(TRANSPORT_HEARTBEAT):
            try:
                self.send(b"")
            except ConnectionError:
                return

    def send(self, data):
        """Sends `data` as one frame; ConnectionError once closed."""
        try:
            with self.sending:
                self.sock.sendall(TRANSPORT_FRAME.pack(len(data)) + data)
        except OSError as e:
            raise ConnectionError(f"the connection ended: {e}") from e

    def recv(self):
        """The next message's bytes, empty frames passed over;
        ConnectionError at the end, or for a frame longer than a message
        may be (ARCH-114), which is not read."""
        while True:
            size, = TRANSPORT_FRAME.unpack(self.read(TRANSPORT_FRAME.size))
            if size > ZESDR_MESSAGE_SIZE:
                raise ConnectionError(f"a frame of {size} bytes, more than {ZESDR_MESSAGE_SIZE}")
            if size:
                return self.read(size)

    def read(self, n):
        """Exactly `n` bytes; ConnectionError at the socket's end."""
        data = bytearray()
        while len(data) < n:
            try:
                chunk = self.sock.recv(n - len(data))
            except OSError as e:
                raise ConnectionError(f"the connection ended: {e}") from e
            if not chunk:
                raise ConnectionError("the server closed the connection")
            data += chunk
        return bytes(data)

    def close(self):
        """Ends a blocked receive and a heartbeat blocked in its send, waits
        for the heartbeat's thread and closes the socket. Called again, or
        from the reader's thread, it does no harm."""
        self.closed.set()
        try:
            self.sock.shutdown(socket.SHUT_RDWR)
        except OSError:
            pass                                 # Already ended, by the server or a close.
        if self.beating is not threading.current_thread():
            self.beating.join()
        self.sock.close()
