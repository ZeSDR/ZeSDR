#
# downmix.py: the downmixers set, and their frames received on this
# computer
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
# The gateware's four downmixers for a program on a computer:
#
#     with Board.connect("zesdr-DA5F.local") as board, Radio(board) as radio:
#         radio.init("1r1t", rx=1, tx=1)
#         with Downmix(radio) as dmx:
#             dmx.set(1, "rx1", -7.02e6, 8)
#             frames = dmx.receive()
#             frames.streams[1], frames.counter
#
# Each downmixer takes RX1 or RX2, moves a band to 0 Hz and decimates it;
# the four streams go out together in frames on the downmixers' slot,
# which downmix_get names, sent to this computer (slots.py: to_client) and
# read over this computer's own socket, connected to the board's address
# and port. The packet is the format's (FMT-001): its header, its
# settings field and its frames' order by the gateware's package
# (bitqan.downmix.packets), its samples by the format's reader, never by a
# layout of its own. Here the 16-bit integers become complex64 samples,
# full scale 1.0 (32767). A packet's every downmixer
# begins at its counter, an instant of the receive rate, and its samples
# follow every `decimation` instants. What a datagram claims is checked
# against its length before a sample is read; one that is no sound packet
# is counted in `refused`. Leaving switches off the downmixers it set,
# then the slot.

from dataclasses import dataclass

import numpy as np

from . import netcheck, words
from .bandplan import finite
from .slots import client_socket, take_down, to_client
from .zesdr_constants import ZESDR_DOWNMIX_BOARD_PORT

from bitqan.downmix.packets import DMX_READER, DMX_TYPE, HEADER_SIZE, SAMPLE_SIZE, order, settings

DMX_DATAGRAM_SIZE = 65535               # The largest UDP payload.
DMX_TIMEOUT = 1.0                       # Seconds receive() waits for a packet by default.
# A sample's largest value, from its fields' width: 32767 for 16 bits.
DMX_FULL_SCALE = 2**(next(p.field.bits for p in DMX_READER.sample.places if p.field.name == "i") - 1) - 1


@dataclass
class Frames:
    """A packet's frames: `counter`, the instant of their first, which is
    every downmixer's first sample's; `settings`, the four downmixers'
    (channel, decimation), 0 RX1 and 1 RX2, decimation 0 for one that is
    off; `streams`, per downmixer that is on its samples, complex64,
    sample k at instant counter + k decimation."""
    counter: int
    settings: list
    streams: dict


def parse(datagram):
    """The Frames of a sound packet of the downmixers; None for anything
    else: less than a header, another type, no frame or a frame of no
    sample, or a length that is not the header and its frames."""
    head = DMX_READER.header.unpack(datagram)
    if head is None or head["type"] != DMX_TYPE:
        return None
    setting_list = settings(head["settings"])
    frame = order(setting_list)
    if not head["frames"] or not frame or len(datagram) != HEADER_SIZE + head["frames"] * len(frame) * SAMPLE_SIZE:
        return None
    fields = DMX_READER.sample.unpack_array(datagram, HEADER_SIZE, head["frames"] * len(frame))
    x = (fields["i"].astype(np.float32) + 1j * fields["q"].astype(np.float32)).astype(np.complex64)
    x = (x / np.float32(DMX_FULL_SCALE)).reshape(head["frames"], len(frame))
    streams = {n: x[:, [k for k, m in enumerate(frame) if m == n]].reshape(-1) for n in sorted(set(frame))}
    return Frames(head["counter"], setting_list, streams)


class Downmix:
    """The downmixers of `radio` (a Radio holding the lease) and their
    frames on this computer, as a context manager; iterated, the Frames as
    they come. `refused` counts the datagrams that were no sound packet;
    `checks`, whether the network checks run (standard error) before the
    first frames are read."""

    def __init__(self, radio, *, checks=True):
        """Takes the radio; nothing is set up until it is entered."""
        self.radio, self.checks = radio, checks
        self.socket, self.undo, self.sdr_mtu, self.refused, self.checked = None, [], None, 0, False

    def __enter__(self):
        """The downmixers' slot sent to this computer's socket; the SDR's
        MTU read. ConnectionError when no IPv4 address of the board is
        known; what was set up is taken down again."""
        try:
            self.sdr_mtu = self.radio.request("net_get").sdr_mtu
            slot = self.state().slot
            self.socket = client_socket()
            to_client(self.radio, self.socket, slot, ZESDR_DOWNMIX_BOARD_PORT, self.undo)
        except BaseException as e:
            self.close(e)
            raise
        return self

    def __exit__(self, exc_type, exc, traceback):
        """The downmixers it set switched off, the slot off, the socket
        closed."""
        self.close(exc)
        return False

    def close(self, exc=None):
        """Takes down what was set up, the last first, and closes the
        socket. A step that fails is raised after the others, or noted on
        `exc`, the exception that ends the block."""
        take_down(self.radio, self.undo, self.socket, exc, "the downmixers")

    def state(self):
        """The four downmixers, their slot, frames and counts: the
        DownmixReply."""
        return self.radio.request("downmix_get")

    def set(self, n, channel, frequency, decimation):
        """Downmixer `n` set to the band around `frequency` Hz from the
        receive LO (negative below it; the server rounds it to its step),
        on `channel`, "rx1" or "rx2", decimated by `decimation`, 4, 8, 16
        or 32; switched off when the Downmix is left. The DownmixReply;
        ValueError, nothing sent, for a value of none of these."""
        if channel not in words.DMX_CHANNELS:
            raise ValueError(f"the channel {channel!r} is none of {', '.join(words.DMX_CHANNELS)}")
        if decimation not in words.DMX_DECIMATIONS or isinstance(decimation, bool):
            raise ValueError(f"the decimation {decimation!r} is none of {words.DMX_DECIMATIONS}")
        hz = round(finite(frequency, "the frequency"))
        if hz != frequency:
            raise ValueError(f"the frequency: {frequency} Hz is no whole number of Hz")
        reply = self.radio.request("downmix_set", downmixer=self.checked_n(n), channel=words.DMX_CHANNELS[channel],
                                   frequency_hz=hz, decimation=decimation)
        if ("downmix_off", {"downmixer": n}) not in self.undo:
            self.undo.append(("downmix_off", {"downmixer": n}))
        return reply

    def off(self, n):
        """Downmixer `n` switched off; the DownmixReply."""
        return self.radio.request("downmix_off", downmixer=self.checked_n(n))

    @staticmethod
    def checked_n(n):
        """`n`, a downmixer's number; ValueError otherwise."""
        if isinstance(n, bool) or not isinstance(n, int) or not 0 <= n < words.DMX_MIXERS:
            raise ValueError(f"the downmixer {n!r} is none of 0 to {words.DMX_MIXERS - 1}")
        return n

    def check(self):
        """The network checks, once, at the rate of the downmixers as they
        are: their samples a second, SAMPLE_SIZE bytes each."""
        rate = sum(d.rate for d in self.state().downmixers if d.decimation) * SAMPLE_SIZE
        netcheck.check(self.radio.board.peer, self.socket, netcheck.NETCHECK_RECEIVE, rate, self.sdr_mtu)
        self.checked = True

    def receive(self, timeout=DMX_TIMEOUT):
        """The next sound packet's Frames, the network checked first the
        first time; TimeoutError after `timeout` seconds without a
        datagram."""
        if self.checks and not self.checked:
            self.check()
        self.socket.settimeout(timeout)
        try:
            while True:
                frames = parse(self.socket.recv(DMX_DATAGRAM_SIZE))
                if frames is not None:
                    return frames
                self.refused += 1
        except TimeoutError:
            raise TimeoutError(f"no frames of the downmixers within {timeout:g} s") from None
        finally:
            self.socket.settimeout(None)

    def __iter__(self):
        """The Frames as they come, without end."""
        while True:
            yield self.receive()
