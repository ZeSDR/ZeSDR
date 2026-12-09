#
# iq.py: the IQ stream on this computer: its samples received and sent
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
# The IQ stream for a program on a computer:
#
#     with Board.connect("zesdr-DA5F.local") as board, Radio(board) as radio:
#         radio.init("1r1t", rx=1, tx=1)
#         with IQ(radio) as iq:
#             iq.stream_rx(1)
#             samples, counter = iq.receive(4096)
#             iq.stream_tx(True)
#             iq.transmit(samples, at=counter + 61_440_000)
#
# Slot 1 is sent to this computer (slots.py: to_client), and the stream's
# packets go both ways over this computer's own socket, connected to the
# board's address and port. The packet is the format's (FMT-001): its
# header and its bit-packed samples by the format's reader
# (bitqan.iqstream.packets), never by a layout of its own. Here, and only
# here, the 12-bit integers become complex samples and back (the rule
# book: IQ samples are complex numbers): complex64, full scale 1.0 (2047),
# a set of two channels a row of two. A packet holds as many sets as the
# SDR's MTU lets slot 1 carry (net_get).
#
# The stream's one sample counter serves both directions: a packet sent
# for counter N plays at instant N (0: at once), samples of any length go
# out as packets back to back (transmit), and in full duplex
# (stream_duplex(True)) the radio returns, for every packet it plays, the
# samples received at the same instants. What a datagram claims is checked
# against its length before a sample is read; one that is no sound sample
# packet is counted in `refused` and changes nothing. Every header read,
# the idle stream's header alone among them, brings the space the board's
# ring announces (REQ-IQ-006), the last one read counting, also when the
# time base has started again; a transmit that is paced sends a packet
# only when that announcement, less what was sent since, holds it, and
# keeps the sample packets it reads meanwhile for receive(). Leaving the
# IQ switches off what it switched on (receive, transmit, full duplex) and
# slot 1.

import time
from collections import deque

import numpy as np

from . import netcheck, words
from .slots import client_socket, take_down, to_client
from .zesdr_constants import ZESDR_IQ_BOARD_PORT, ZESDR_IQ_SLOT

from bitqan.iqstream.packets import (IQ_FREE_KB_MORE, IQ_FREE_UNIT, IQ_HEADER_SIZE, IQ_READER,
                                     IQ_SAMPLE_SIZE, IQ_TYPE_SAMPLES, channel_count)

IQ_DATAGRAM_SIZE = 65535                # The largest UDP payload.
IQ_TIMEOUT = 1.0                        # Seconds receive() waits for its sets by default.
IQ_REPLY_TIMEOUT = 0.1                  # Seconds reply() waits for a packet's reply by default.
IQ_SPACE_TIMEOUT = 5.0                  # Seconds a paced transmit waits for space by default.
# What was sent this long before an announcement was read may not be in it:
# it was on its way to the ring when the board announced its space.
IQ_ON_THE_WAY = 0.01
IQ_PENDING_MAX = 4096                   # Sample packets a paced transmit keeps for receive().
# A sample's largest value, from its fields' width: 2047 for 12 bits.
IQ_FULL_SCALE = 2**(next(p.field.bits for p in IQ_READER.sample.places if p.field.name == "i") - 1) - 1


def check_mask(mask):
    """`mask`, a channel mask of 1 to words.IQ_MASK_MAX; ValueError
    otherwise."""
    if isinstance(mask, bool) or not isinstance(mask, int) or not 1 <= mask <= words.IQ_MASK_MAX:
        raise ValueError(f"the channels: {mask!r} is no mask from 1 to {words.IQ_MASK_MAX}")
    return mask


def pack(samples, mask=1):
    """Complex samples (full scale 1.0), a set a row, as a packet's body:
    rounded and clipped to the sample's bits, packed by the format."""
    x = np.asarray(samples, dtype=np.complex64).reshape(-1) * np.float32(IQ_FULL_SCALE)
    i = np.clip(np.rint(x.real), -IQ_FULL_SCALE, IQ_FULL_SCALE).astype(np.int16)
    q = np.clip(np.rint(x.imag), -IQ_FULL_SCALE, IQ_FULL_SCALE).astype(np.int16)
    return IQ_READER.sample.pack_array(i=i, q=q)


def unpack(data, mask, sets, offset=0):
    """`sets` sets of `mask`'s channels from `data` at `offset` as
    complex64 samples (full scale 1.0): one channel a vector, two a row of
    two per set."""
    count = channel_count(mask)
    fields = IQ_READER.sample.unpack_array(data, offset, sets * count)
    x = (fields["i"].astype(np.float32) + 1j * fields["q"].astype(np.float32)).astype(np.complex64)
    x /= np.float32(IQ_FULL_SCALE)
    return x if count == 1 else x.reshape(-1, count)


def header_of(sets, counter, mask):
    """A sample packet's header: `sets` sets of `mask` for `counter` (0:
    at once), as the format lays it out."""
    return IQ_READER.header.pack(type=IQ_TYPE_SAMPLES, free_kb=IQ_FREE_KB_MORE, sets=sets, channels=mask,
                                 counter=counter)


def packet(samples, counter=0, mask=1):
    """A sample packet of `samples` (one set a row) for `counter` (0: at
    once), its header the format's."""
    body = pack(samples, mask)
    return header_of(len(body) // (IQ_SAMPLE_SIZE * channel_count(mask)), counter, mask) + body


def header(datagram):
    """The header's fields of a packet of the stream, a sample packet or
    the header alone the stream sends while idle (type, free_kb, sets,
    channels, counter); None for less than a header or another type."""
    fields = IQ_READER.header.unpack(datagram)
    if fields is None or fields["type"] != IQ_TYPE_SAMPLES:
        return None
    return fields


def sound(fields, size):
    """Whether a header's `fields`, of a datagram of `size` bytes, are a
    sound sample packet's: some sets, a mask of 1 to IQ_MASK_MAX, and
    exactly the bytes its sets claim."""
    mask = fields["channels"]
    return bool(fields["sets"]) and 1 <= mask <= words.IQ_MASK_MAX and \
        size - IQ_HEADER_SIZE == fields["sets"] * channel_count(mask) * IQ_SAMPLE_SIZE


def unpack_packets(heads):
    """Sample packets from (counter, mask, sets, body) of sound packets:
    (counter, mask, samples) each, the bodies of consecutive packets of
    one mask unpacked together, so that the reader's cost per call is paid
    once for them all."""
    out, first = [], 0
    while first < len(heads):
        mask = heads[first][1]
        last = first
        while last < len(heads) and heads[last][1] == mask:
            last += 1
        group = heads[first:last]
        x = unpack(b"".join(body for *_, body in group), mask, sum(sets for _, _, sets, _ in group))
        cuts = np.cumsum([sets for _, _, sets, _ in group])[:-1]
        out += [(counter, mask, samples) for (counter, *_), samples in zip(group, np.split(x, cuts))]
        first = last
    return out


def parse(datagram):
    """(counter, mask, samples) of a sound sample packet; None for anything
    else: less than a header, another type, no sets (the header alone the
    stream sends while idle), a mask outside 1 to IQ_MASK_MAX, or fewer
    bytes than its sets claim."""
    fields = header(datagram)
    if fields is None or not sound(fields, len(datagram)):
        return None
    mask = fields["channels"]
    return fields["counter"], mask, unpack(datagram, mask, fields["sets"], IQ_HEADER_SIZE)


class IQ:
    """The IQ stream of `radio` (a Radio holding the lease) on this
    computer, as a context manager. Channels are masks: 1 channel 1, 2
    channel 2, 3 both. `refused` counts the datagrams read that were no
    sound sample packet, the idle stream's header alone among them;
    `checks`, whether the network checks run (standard error) before
    receive or transmit is switched on. `space` is the room for packets
    in the board's ring, in bytes, as the last header read announced it
    less what was sent since (REQ-IQ-006); `lost` counts the sample
    packets a paced transmit read beyond the IQ_PENDING_MAX it keeps."""

    def __init__(self, radio, *, checks=True):
        """Takes the radio; nothing is set up until the IQ is entered."""
        self.radio, self.checks = radio, checks
        self.socket, self.undo, self.sdr_mtu, self.refused = None, [], None, 0
        self.space, self.last_counter, self.sent, self.pending, self.lost = 0, -1, [], deque(), 0

    def __enter__(self):
        """Slot 1 sent to this computer's socket; the SDR's MTU read.
        ConnectionError when no IPv4 address of the board is known; what
        was set up is taken down again."""
        try:
            self.sdr_mtu = self.radio.request("net_get").sdr_mtu
            self.socket = client_socket()
            to_client(self.radio, self.socket, ZESDR_IQ_SLOT, ZESDR_IQ_BOARD_PORT, self.undo)
        except BaseException as e:
            self.close(e)
            raise
        return self

    def __exit__(self, exc_type, exc, traceback):
        """What the IQ switched on switched off, slot 1 off, the socket
        closed."""
        self.close(exc)
        return False

    def close(self, exc=None):
        """Takes down what was set up, the last first, and closes the
        socket. A step that fails is raised after the others, or noted on
        `exc`, the exception that ends the block."""
        take_down(self.radio, self.undo, self.socket, exc, "the IQ stream")

    def switched(self, name, off, **fields):
        """The request `name` with `fields`, its undoing `off` noted once:
        its StreamReply."""
        reply = self.radio.request(name, **fields)
        if (name, off) not in self.undo:
            self.undo.append((name, off))
        return reply

    def stream_rx(self, channels, sets=0):
        """Receive on `channels` (0: off), `sets` sets a packet (0: as many
        as a packet holds at the SDR's MTU, max_sets), after the network
        checks for the stream's rate; the StreamReply."""
        if channels and not sets:
            sets = self.max_sets(check_mask(channels))
        if channels and self.checks:
            rate = self.radio.rx.rate * channel_count(check_mask(channels)) * IQ_SAMPLE_SIZE
            netcheck.check(self.radio.board.peer, self.socket, netcheck.NETCHECK_RECEIVE, rate, self.sdr_mtu)
        return self.switched("stream_rx", {"channels": 0}, channels=channels, sets=sets)

    def stream_tx(self, on):
        """The stream as transmit's source, playing, the amplifier and the
        chip's transmit, on or off, after the network checks at the most it
        carries (both channels at the transmit rate); the StreamReply."""
        if on and self.checks:
            rate = self.radio.tx.rate * words.IQ_SET_CHANNELS_MAX * IQ_SAMPLE_SIZE
            netcheck.check(self.radio.board.peer, self.socket, netcheck.NETCHECK_TRANSMIT, rate, self.sdr_mtu)
        return self.switched("stream_tx", {"on": False}, on=on)

    def stream_duplex(self, on):
        """Full duplex on or off; the StreamReply."""
        return self.switched("stream_duplex", {"on": False}, on=on)

    def counter(self):
        """The sample counter now."""
        return self.radio.request("stream_get").counter

    def max_sets(self, mask):
        """Sets one packet of `mask`'s channels holds at the SDR's MTU:
        485 of one channel, 242 of two, at 1500 bytes."""
        payload = self.sdr_mtu - words.NET_IP_UDP_SIZE - IQ_HEADER_SIZE
        return payload // (IQ_SAMPLE_SIZE * channel_count(mask))

    def drain(self):
        """Drops what has arrived and not been read, the packets a paced
        transmit kept among it."""
        self.pending.clear()
        self.waiting()

    def transmit(self, samples, at=0, mask=1, paced=False, timeout=IQ_SPACE_TIMEOUT):
        """Sends samples of any length (a set a row) to play from counter
        `at` on, or at once (0): packed in one go, split into as many
        packets as they need, each for the counter of its first set (or
        0), and sent in one tight loop, so that they play back to back.
        Without `at`, they follow on only while this computer sends faster
        than they play; a counter ahead of counter() keeps them together.
        `paced`: each packet sent only when the board's announced space
        holds it (REQ-IQ-006), so that none is lost however far ahead
        they are; the announcements come with every packet of the stream,
        while receive is off every stream_idle milliseconds, and
        TimeoutError when none makes room within `timeout` seconds. What
        the stream did with them is stream_get's tx_* counts."""
        count = channel_count(check_mask(mask))
        x = np.asarray(samples, dtype=np.complex64).reshape(-1, count)
        step = self.max_sets(mask)

        # Packed in one go, so that the reader's cost per call is paid
        # once; each packet's body a slice of it behind its header.
        body, set_size = pack(x, mask), count * IQ_SAMPLE_SIZE
        for first in range(0, len(x), step):
            sets = min(step, len(x) - first)
            start = first * set_size
            datagram = header_of(sets, at + first if at else 0, mask) + body[start:start + sets * set_size]
            if paced:
                self.wait_for_space(len(datagram), timeout)
            self.socket.send(datagram)

    def wait_for_space(self, size, timeout):
        """Returns once `size` bytes may be sent by the announced space,
        taken off it; reads the stream's datagrams meanwhile, the last
        announcement of all that wait counting, and keeps the sample
        packets among them for receive(). TimeoutError after `timeout`
        seconds."""
        end = time.monotonic() + timeout
        while not self.take(size):
            # Every datagram that waits, the first one waited for.
            left = end - time.monotonic()
            if left <= 0:
                raise TimeoutError(f"the board announced no space for {size} bytes within {timeout} s "
                                   "(stream_idle sets how often it announces while receive is off)")
            self.socket.settimeout(left)
            try:
                datagrams = [self.socket.recv(IQ_DATAGRAM_SIZE)]
            except TimeoutError:
                continue
            finally:
                self.socket.settimeout(None)
            datagrams += self.waiting()

            # Their headers heard, their samples kept.
            for datagram in datagrams:
                got = self.read(datagram)
                if got is None:
                    continue
                if len(self.pending) < IQ_PENDING_MAX:
                    self.pending.append(got)
                else:
                    self.lost += 1

    def take(self, size):
        """Whether `size` bytes fit the space; taken off it if so."""
        if size > self.space:
            return False
        self.space -= size
        self.sent.append((time.monotonic(), size))
        return True

    def waiting(self):
        """The datagrams that have arrived and were not read, without a
        wait."""
        found = []
        self.socket.setblocking(False)
        try:
            while True:
                found.append(self.socket.recv(IQ_DATAGRAM_SIZE))
        except BlockingIOError:
            return found
        finally:
            self.socket.setblocking(True)

    def heard(self, fields):
        """A header's announcement taken unless it is of the last one's
        instant again: the space it announces, less what was sent
        IQ_ON_THE_WAY before."""
        # The same instant again tells nothing new. A counter below the
        # last one is a new run's: the time base starts again from 0 once
        # both directions have been off (ARCH-022).
        if fields["counter"] == self.last_counter:
            return
        self.last_counter = fields["counter"]
        now = time.monotonic()
        self.sent = [(at, size) for at, size in self.sent if at > now - IQ_ON_THE_WAY]
        self.space = fields["free_kb"] * IQ_FREE_UNIT - sum(size for _, size in self.sent)

    def read(self, datagram):
        """A datagram's header heard and its packet parsed, as parse()
        gives it; `refused` counts one that is no sound sample packet."""
        fields = header(datagram)
        if fields is not None:
            self.heard(fields)
        got = parse(datagram)
        if got is None:
            self.refused += 1
        return got

    def headers(self, timeout):
        """The header's fields of every packet of the stream as it comes,
        the idle stream's header alone among them, each heard as an
        announcement; the samples of a packet read here are not kept.
        TimeoutError after `timeout` seconds without a datagram."""
        self.socket.settimeout(timeout)
        try:
            while True:
                datagram = self.socket.recv(IQ_DATAGRAM_SIZE)
                fields = header(datagram)
                if fields is not None:
                    self.heard(fields)
                    yield fields
        finally:
            self.socket.settimeout(None)

    def packets(self, timeout):
        """The sound sample packets as they come, parsed, those a paced
        transmit kept first; TimeoutError after `timeout` seconds without a
        datagram."""
        while self.pending:
            yield self.pending.popleft()
        self.socket.settimeout(timeout)
        try:
            while True:
                got = self.read(self.socket.recv(IQ_DATAGRAM_SIZE))
                if got is not None:
                    yield got
        finally:
            self.socket.settimeout(None)

    def receive(self, sets, timeout=IQ_TIMEOUT):
        """The next `sets` sets that arrive, packet after packet, and the
        counter of the first: (samples, counter), read at the wire's rate
        (collect). The stream sends them while stream_rx is on; a gap
        shows as a jump of the counters, which this does not fill, and
        which collect() shows. TimeoutError when they do not all come with
        no more than `timeout` seconds between two datagrams; ValueError
        for fewer than one set."""
        if sets < 1:
            raise ValueError(f"{sets} sets: receive takes one or more")
        got = self.collect(sets=sets, timeout=timeout)
        have = sum(len(x) for *_, x in got)
        if have < sets:
            raise TimeoutError(f"{have} of {sets} sets received")
        return np.concatenate([x for *_, x in got])[:sets], got[0][0]

    def collect(self, sets=None, seconds=None, until=None, timeout=IQ_TIMEOUT):
        """The sound sample packets that arrive, as (counter, mask,
        samples), those a paced transmit kept first: read until `sets` sets
        have come, `seconds` have passed or until(counter) of a packet is
        true, or a silence of `timeout` seconds; what came by then. Their
        headers are read as they come and their samples unpacked together
        at the end, so that it keeps up with the wire's rate where
        packets() parses each as it comes. Every header is heard as an
        announcement; `refused` counts what is no sound sample packet."""
        heads = []
        end = None if seconds is None else time.monotonic() + seconds
        done = list(self.pending)
        self.pending.clear()
        have = sum(len(x) for *_, x in done)
        self.socket.settimeout(timeout)
        try:
            while (sets is None or have < sets) and (end is None or time.monotonic() < end):
                # A datagram's header: heard, and the packet kept if sound.
                try:
                    datagram = self.socket.recv(IQ_DATAGRAM_SIZE)
                except TimeoutError:
                    break
                fields = header(datagram)
                if fields is not None:
                    self.heard(fields)
                if fields is None or not sound(fields, len(datagram)):
                    self.refused += 1
                    continue
                size = fields["sets"] * channel_count(fields["channels"]) * IQ_SAMPLE_SIZE
                heads.append((fields["counter"], fields["channels"], fields["sets"],
                              datagram[IQ_HEADER_SIZE:IQ_HEADER_SIZE + size]))
                have += fields["sets"]
                if until is not None and until(fields["counter"]):
                    break
        finally:
            self.socket.settimeout(None)
        return done + unpack_packets(heads)

    def duplex(self, samples, mask=1, timeout=IQ_REPLY_TIMEOUT):
        """One packet sent at once and its reply in full duplex: the
        samples received at the same instants, as many sets, on the
        receive channels stream_rx set. TimeoutError when none comes."""
        self.send(samples, mask)
        return self.reply(len(samples), timeout)

    def send(self, samples, mask=1):
        """One packet sent at once, its reply left for reply(), so that
        the next goes out while the last reply is worked on. ValueError
        for more sets than a packet holds."""
        x = np.asarray(samples, dtype=np.complex64).reshape(-1, channel_count(check_mask(mask)))
        if len(x) > self.max_sets(mask):
            raise ValueError(f"{len(x)} sets: a packet holds {self.max_sets(mask)} of these channels")
        self.socket.send(packet(x, 0, mask))

    def reply(self, sets, timeout=IQ_REPLY_TIMEOUT):
        """The next reply of `sets` sets in full duplex (duplex's second
        half); TimeoutError when none comes."""
        try:
            for _, _, x in self.packets(timeout):
                if len(x) == sets:
                    return x
        except TimeoutError:
            raise TimeoutError("no reply in full duplex") from None
