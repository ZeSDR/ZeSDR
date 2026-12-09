#
# netcheck.py: whether this computer's network can carry a stream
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
# The network checks (REQ-HOST-004), run before a stream's first packet when
# its rate is above network_check_rate, in either direction, printed to
# standard error and never stopping the take. Three steps: gather() reads
# the figures of this computer (the route's interface, its MTU and the
# largest it takes, the socket's buffer and its limit), the link's and the
# buffer's apart, so that one that cannot be read leaves the other;
# findings(), a plain function of the figures, decides; report() prints
# each finding with its commands, complete, to be pasted as they stand.
# The thresholds are the shared constants' (ARCH-098), which zesdr-play
# warns at too. A board on the Unix socket is no network: nothing is
# checked.

import json
import shlex
import socket
import subprocess
from dataclasses import dataclass
from pathlib import Path

from .report import report
from .zesdr_constants import ZESDR_JUMBO_MTU, ZESDR_NETWORK_CHECK_RATE, ZESDR_SOCKET_BUFFER_SIZE

NETCHECK_TIMEOUT = 5.0                         # Seconds `ip` may take.
NETCHECK_MIB = 1 << 20
NETCHECK_RECEIVE, NETCHECK_TRANSMIT = "receive", "transmit"
# Per direction: the kernel's limit, the socket's option, the persistent
# file's name.
NETCHECK_BUFFERS = {
    NETCHECK_RECEIVE: ("net.core.rmem_max", "SO_RCVBUF", "90-zesdr-rmem.conf"),
    NETCHECK_TRANSMIT: ("net.core.wmem_max", "SO_SNDBUF", "90-zesdr-wmem.conf"),
}
# What gathering a figure may raise: `ip`'s failures, a file or a field
# that is not there or not a number.
NETCHECK_UNREADABLE = (OSError, subprocess.SubprocessError, ValueError, LookupError)


@dataclass(frozen=True)
class Figures:
    """What this computer offers a stream: the SDR's MTU, `sdr_mtu`;
    `interface`, the route's to the board, its `mtu` and `max_mtu` (the
    largest it takes); the socket's `buffer` as the kernel set it and its
    `buffer_limit`, in bytes. A part that could not be read is None, and
    `unread` says why, a text each."""
    sdr_mtu: int
    interface: str = None
    mtu: int = None
    max_mtu: int = None
    buffer: int = None
    buffer_limit: int = None
    unread: tuple = ()


@dataclass(frozen=True)
class Finding:
    """One finding: its `label` (Warning or Note), its `text` and its
    `commands`, each complete."""
    label: str
    text: str
    commands: tuple


def mib(size):
    """`size` bytes as MiB, for a person."""
    return f"{size / NETCHECK_MIB:.1f} MiB"


def ip_json(*args):
    """The JSON that `ip -j ARGS` prints. OSError, CalledProcessError or
    ValueError when it fails."""
    r = subprocess.run(["ip", "-j", *args], capture_output=True, text=True, check=True, timeout=NETCHECK_TIMEOUT)
    return json.loads(r.stdout)


def gather_link(peer):
    """The interface of the kernel's route to the board at the IP address
    `peer`, its MTU and the largest it takes, as a dict of Figures'
    fields."""
    interface = ip_json("route", "get", peer)[0]["dev"]
    return dict(interface=interface, mtu=int(Path(f"/sys/class/net/{interface}/mtu").read_text()),
                max_mtu=int(ip_json("-d", "link", "show", "dev", interface)[0]["max_mtu"]))


def gather_buffer(sock, direction):
    """The socket's buffer in `direction` as the kernel set it (it reports
    twice what it gives) and the kernel's limit, as a dict of Figures'
    fields."""
    limit, option, _ = NETCHECK_BUFFERS[direction]
    return dict(buffer=sock.getsockopt(socket.SOL_SOCKET, getattr(socket, option)) // 2,
                buffer_limit=int(Path("/proc/sys", *limit.split(".")).read_text()))


def gather(peer, sock, direction, sdr_mtu):
    """The Figures of this computer for a stream with the board at the IP
    address `peer`, on the socket `sock`, in `direction`, the SDR's MTU
    `sdr_mtu`; the link's and the buffer's read apart, a part that cannot
    be read None with its reason in `unread`."""
    fields, unread = {}, []
    for what, read in (("the link", lambda: gather_link(peer)),
                       ("the buffer", lambda: gather_buffer(sock, direction))):
        try:
            fields.update(read())
        except NETCHECK_UNREADABLE as e:
            unread.append(f"{what} was not checked: {e}")
    return Figures(sdr_mtu, unread=tuple(unread), **fields)


def findings(rate, direction, figures):
    """The findings for a stream of `rate` bytes a second in `direction`
    with `figures`: none at network_check_rate or below; else each that
    holds, with its commands, and a warning for each part not read."""
    if rate <= ZESDR_NETWORK_CHECK_RATE:
        return []
    f = figures
    found = [Finding("Warning", text, ()) for text in f.unread]

    # The MTU: packets larger than the interface takes cannot pass; an
    # interface that takes jumbo frames carries the same in fewer.
    if f.interface is not None:
        dev = shlex.quote(f.interface)
        if f.mtu < f.sdr_mtu:
            found.append(Finding("Warning", f"{f.interface}'s MTU is {f.mtu}, below the SDR's {f.sdr_mtu}: "
                                            f"the stream's packets cannot pass",
                                 (f"sudo ip link set dev {dev} mtu {f.sdr_mtu}",)))
        elif f.sdr_mtu < ZESDR_JUMBO_MTU <= f.max_mtu:
            commands = (f"sudo ip link set dev {dev} mtu {ZESDR_JUMBO_MTU}",) if f.mtu < ZESDR_JUMBO_MTU else ()
            commands += (f'radio.request("net_mtu", limit="MTU_LIMIT_SDR", bytes={ZESDR_JUMBO_MTU})',)
            found.append(Finding("Note", f"{f.interface} takes jumbo frames: the SDR's MTU at {ZESDR_JUMBO_MTU}, "
                                         f"every switch on the way taking them too, carries the same samples "
                                         f"in fewer packets", commands))

    # The buffer: the kernel's limit caps it; below the limit the program
    # asked for less.
    if f.buffer is not None:
        limit, option, conf = NETCHECK_BUFFERS[direction]
        size = ZESDR_SOCKET_BUFFER_SIZE
        if f.buffer_limit < size:
            found.append(Finding("Warning", f"{limit} is {mib(f.buffer_limit)}, below {mib(size)}: it caps the "
                                            f"socket's {direction} buffer",
                                 (f"sudo sysctl -w {limit}={size}",
                                  f"f=$(mktemp) && echo '{limit}={size}' > \"$f\" && "
                                  f"sudo install -m 644 \"$f\" /etc/sysctl.d/{conf} && rm \"$f\"")))
        if f.buffer < min(size, f.buffer_limit):
            found.append(Finding("Warning", f"the socket's {direction} buffer is {mib(f.buffer)}, below "
                                            f"{mib(size)}: the program asked for less",
                                 (f"sock.setsockopt(socket.SOL_SOCKET, socket.{option}, {size})",)))
    return found


def check(peer, sock, direction, rate, sdr_mtu, stream=None):
    """The network checks for a stream with the board at `peer` on
    `sock`, in `direction` (NETCHECK_RECEIVE or NETCHECK_TRANSMIT), at
    `rate` bytes a second, the SDR's MTU `sdr_mtu`: the findings reported
    to `stream` (standard error by default) and returned. Nothing is read
    at network_check_rate or below, nor for a board on the Unix socket
    (`peer` None). ValueError for another direction."""
    if direction not in NETCHECK_BUFFERS:
        raise ValueError(f"the direction {direction!r} is neither {NETCHECK_RECEIVE} nor {NETCHECK_TRANSMIT}")
    if rate <= ZESDR_NETWORK_CHECK_RATE or peer is None:
        return []
    found = findings(rate, direction, gather(peer, sock, direction, sdr_mtu))
    for finding in found:
        report(finding.label, finding.text, finding.commands, stream)
    return found
