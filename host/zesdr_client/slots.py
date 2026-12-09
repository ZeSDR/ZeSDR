#
# slots.py: a UDP slot of the board sent to this computer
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
# What the IQ stream (iq.py, slot 1), the downmixers (downmix.py, slot 2)
# and the spectrum engine's scans (spectrum.py, slot 3) all do on this
# computer: a UDP socket on a port the system chooses, its buffers asked
# for the shared constants' size; the board's slot sent to it
# (slot_ethernet's to_client: this computer as the server's connection
# sees it); the socket connected to the board's IPv4 address and the
# slot's port, so that it takes the slot's datagrams and no other (a
# stream takes packets only from the one remote it was given); and the
# take-down of what each set up, the last first, its socket closed.
# Plain Python.

import ipaddress
import socket

from .zesdr_constants import ZESDR_SOCKET_BUFFER_SIZE


def client_socket():
    """A UDP socket bound to a port of this computer that the system
    chooses, both its buffers asked for ZESDR_SOCKET_BUFFER_SIZE (the
    kernel caps them at its limits, which netcheck tells)."""
    sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    for option in (socket.SO_RCVBUF, socket.SO_SNDBUF):
        sock.setsockopt(socket.SOL_SOCKET, option, ZESDR_SOCKET_BUFFER_SIZE)
    sock.bind(("", 0))
    return sock


def to_client(radio, sock, slot, board_port, undo):
    """The board's slot `slot`, from its port `board_port`, sent to `sock`
    (to_client), and `sock` connected to the board's address and the
    slot's port. Its switching off, slot_off, is appended to `undo` as
    (name, fields) once the slot is bound. Returns the Slot reply;
    ConnectionError when no IPv4 address of the board is known."""
    reply = radio.request("slot_ethernet", slot=slot, port=board_port, remote_port=sock.getsockname()[1],
                          to_client=True)
    undo.append(("slot_off", {"slot": slot}))
    sock.connect((board_address(slot, reply.board, radio.board.peer), reply.port))
    return reply


def take_down(radio, undo, sock, exc, what):
    """Takes down what was set up: each request of `undo`, (name, fields),
    the last first, through `radio`, then closes `sock` (None: none). A
    step that fails does not stop the others: the first failure is raised
    after them, or, where `exc` (the exception that ends the block) is
    given, noted on it, naming `what` was taken down."""
    failed = None
    while undo:
        name, fields = undo.pop()
        try:
            radio.request(name, **fields)
        except Exception as e:
            failed = failed or e
    if sock is not None:
        sock.close()
    if failed is not None and exc is None:
        raise failed
    if failed is not None:
        exc.add_note(f"taking {what} down failed: {failed}")


def board_address(slot, *addresses):
    """The first of `addresses` that is an IPv4 address (the slot's reply
    first, then the connection's peer); ConnectionError naming `slot` when
    none is: its datagrams are taken from the board alone."""
    for address in addresses:
        try:
            return str(ipaddress.IPv4Address(address or ""))
        except ValueError:
            continue
    raise ConnectionError(f"no IPv4 address of the board is known ({', '.join(map(repr, addresses))}): slot "
                          f"{slot} cannot send to this computer from the board alone")
