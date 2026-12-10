#
# spectrum.py: the spectrum engine's scans received on this computer and
# joined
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
# The spectrum engine's scans on the computer, shared by radio.spectrum() and
# waterfall.py:
#
#   - ScanAssembler: datagrams in, whole scans out. Each frame is put
#     together by the format's one join (packets.Frames, which refuses and
#     counts every datagram that is no sound block); a scan is band 0's
#     frame and the next bands' in turn, and one with a frame missing is
#     dropped and counted. A take's records, whole frames already, follow
#     the same rule (take()).
#   - Stitcher and Blocks: a scan's frames joined, a block of bands at a
#     time. Bin b of band p lies at LO_p + (b - M/2) rate / M; where two
#     bands' bins overlap, each frequency is taken from the band whose LO
#     is nearest, so that the bands meet halfway between their LOs without
#     a seam. Values in dB by packets.to_db().
#   - Receiver: a socket's datagrams into whole scans, as they come, with
#     the counts of what came, the one receiving loop of the scans.
#   - Spectrum: radio.spectrum(plan), the scan set up on the board and
#     taken down again, its datagrams received on a socket of its own,
#     slot 3 sending to it (`to_client`) from the board's IPv4 address
#     alone; iterated, its scans joined (Scan); its `receiver`, the scans
#     as they come, for a program that joins them itself.
#
# It needs NumPy, and the gateware's package for the format's reader
# (the gateware release's python/bitqan, plain Python), which the
# environment puts on the import path.

import socket
import time

import numpy as np

from . import netcheck
from .slots import client_socket, take_down, to_client
from .zesdr_constants import ZESDR_SPECTRUM_BOARD_PORT, ZESDR_SPECTRUM_SLOT

from bitqan.spectrum_engine.packets import Frames, to_db

SPECTRUM_DATAGRAM_SIZE = 65535          # The largest UDP payload.
SPECTRUM_TIMEOUT = 10.0                 # Seconds without a scan before a scan is given up.
SPECTRUM_GAP = 1.5                      # Bins between two frequencies that make a gap.


class ScanAssembler:
    """Datagrams of a scan of `bands` bands in, whole scans out: a scan
    is band 0's whole frame and the next bands' in turn. `dropped` counts
    the scans with a frame missing, `refused` the datagrams that are no
    sound block (Frames)."""

    def __init__(self, bands):
        """No scan under way, nothing dropped."""
        self.frames, self.bands = Frames(), bands
        self.current, self.dropped = None, 0

    @property
    def refused(self):
        """The datagrams refused so far."""
        return self.frames.refused

    def add(self, datagram):
        """One datagram in. Returns the scan it completes, a list of
        frames as Frames gives them (band, counter, fields, first bin,
        values), band 0's first; else None."""
        frame = self.frames.add(datagram)
        return None if frame is None else self.take(frame)

    def take(self, frame):
        """One whole frame in, as Frames gives it (band, counter, fields,
        first bin, values), by the one rule of a scan, which a take's
        records (waterfall.py) follow as the datagrams do. Returns the scan
        it completes, band 0's frame first; else None."""
        # The frame into the scan under way: band 0 begins one, the next
        # band goes on with it, any other ends it as lost.
        band = frame[0]
        if band == 0:
            self.dropped += self.current is not None
            self.current = [frame]
        elif self.current is not None and band == len(self.current):
            self.current.append(frame)
        else:
            self.dropped += self.current is not None
            self.current = None
        if self.current is None or len(self.current) < self.bands:
            return None
        scan, self.current = self.current, None
        return scan


class Stitcher:
    """The bands' latest frames joined into one spectrum."""

    def __init__(self, los, rate):
        """`los`: the bands' LOs in Hz, in band order; `rate`: the sample
        rate in Hz."""
        self.los = list(los)
        self.rate = rate
        self.latest = {}                # band: (frequencies, dB)
        self.layout = {}                # Each frame's shape: its frequencies, the bins kept.

    def add(self, band, fields, first, values):
        """A whole frame of `band` (its fields, its first bin and its
        values, as Frames gives them) in, replacing the band's older one:
        only its bins nearest to its own LO are kept, in dB. A band without
        an LO is ignored."""
        if band >= len(self.los):
            return
        size = 2**fields["fft_size"]
        key = (band, size, first, len(values))
        if key not in self.layout:
            # The bin's width first.
            b = first + np.arange(len(values))
            f = self.los[band] + (b - size // 2) * (self.rate / size)
            # Only what is nearer to this band's LO than to any other's; on
            # a tie, the upper band's: a band's bins reach M/2 below its LO
            # but only M/2 - 1 above, so the bin halfway between two
            # adjacent LOs is the upper band's first.
            distance = np.abs(f[:, None] - np.array(self.los)[None, :])
            nearest = len(self.los) - 1 - np.argmin(distance[:, ::-1], axis=1)
            self.layout[key] = (f, nearest == band)
        f, keep = self.layout[key]
        self.latest[band] = (f[keep], to_db(values[keep], fields))

    def spectrum(self):
        """(frequencies, dB), ascending, with a NaN inserted wherever two
        bins lie more than SPECTRUM_GAP bins apart."""
        if not self.latest:
            return np.array([]), np.array([])
        f = np.concatenate([v[0] for v in self.latest.values()])
        db = np.concatenate([v[1] for v in self.latest.values()])
        order = np.argsort(f)
        f, db = f[order], db[order]
        step = np.min(np.diff(f)) if len(f) > 1 else 1.0
        gaps = np.nonzero(np.diff(f) > SPECTRUM_GAP * step)[0]
        return np.insert(f, gaps + 1, f[gaps] + step), np.insert(db, gaps + 1, np.nan)


class Blocks:
    """The bands in blocks, each joined on its own: `counts` bands to a block,
    in order (4,2: bands 0-3 one spectrum, 4-5 another). A gap between
    blocks is no part of either."""

    def __init__(self, los, rate, counts=None):
        """The bands' `los` and the `rate` as Stitcher takes them; `counts`
        bands to a block (None: one block); ValueError if they do not add
        up to the LOs."""
        counts = counts or [len(los)]
        if sum(counts) != len(los):
            raise ValueError(f"{sum(counts)} bands in the blocks, {len(los)} LOs")
        firsts = np.cumsum([0] + counts[:-1])
        self.blocks = [(first, Stitcher(los[first:first + n], rate)) for first, n in zip(firsts, counts)]

    def add(self, band, fields, first_bin, values):
        """A whole frame in, into the block its band belongs to, under its
        number within that block."""
        for first, stitcher in self.blocks:
            if first <= band < first + len(stitcher.los):
                stitcher.add(band - first, fields, first_bin, values)

    def join(self, scan):
        """A scan's frames (as ScanAssembler gives them) in; each block's
        spectrum, [(frequencies, dB), ...]."""
        for band, _, fields, first, values in scan:
            self.add(band, fields, first, values)
        return [stitcher.spectrum() for _, stitcher in self.blocks]


class Scan:
    """One scan: `counter`, band 0's sample counter; `blocks`, each
    block's (frequencies in Hz, dB) as NumPy arrays; `hz` and `db`, the
    blocks one after another, a NaN halfway between two."""

    def __init__(self, counter, blocks):
        """Takes the counter and the blocks' spectra."""
        self.counter, self.blocks = counter, blocks
        hz, db = [], []
        for f, values in blocks:
            if hz:
                hz.append([(hz[-1][-1] + f[0]) / 2])
                db.append([np.nan])
            hz.append(f)
            db.append(values)
        self.hz, self.db = np.concatenate(hz), np.concatenate(db)


class Receiver:
    """A socket's datagrams of a scan of `bands` bands into whole scans:
    `counts`, the datagrams and their bytes, the scans dropped and the
    datagrams refused so far; `timeout`, the seconds without a whole scan
    after which scans() raises TimeoutError."""

    def __init__(self, sock, bands, timeout):
        """Takes the socket, the scan's bands and the time-out."""
        self.socket, self.timeout = sock, timeout
        self.assembler = ScanAssembler(bands)
        self.counts = dict(packets=0, bytes=0, dropped=0, refused=0)

    def scans(self, tick=None):
        """The scans as they come, each a list of frames as ScanAssembler
        gives them, without end; with `tick`, a None as well every `tick`
        seconds, also while datagrams come and no scan, so that a caller
        can do its own work between. TimeoutError after `timeout` seconds
        without a whole scan."""
        last = shown = time.monotonic()
        while True:
            # The time-out, the tick, then the next datagram within both.
            now = time.monotonic()
            if now - last >= self.timeout:
                raise TimeoutError(f"no whole scan within {self.timeout:g} s")
            if tick and now - shown >= tick:
                shown = now
                yield None
            wait = self.timeout - (now - last)
            self.socket.settimeout(min(wait, tick) if tick else wait)
            try:
                datagram = self.socket.recv(SPECTRUM_DATAGRAM_SIZE)
            except socket.timeout:
                continue

            # The datagram counted and into the scan under way.
            scan = self.assembler.add(datagram)
            self.counts.update(packets=self.counts["packets"] + 1, bytes=self.counts["bytes"] + len(datagram),
                               dropped=self.assembler.dropped, refused=self.assembler.refused)
            if scan is not None:
                last = time.monotonic()
                yield scan


class Spectrum:
    """radio.spectrum(plan): the scan of a BandPlan as a context manager.
    Entered, it sets the scan up on the board; iterated, it gives the
    scans joined; `receiver` gives them as they come; left, it stops the
    scan and switches slot 3 off."""

    def __init__(self, radio, plan, timeout=None, checks=True):
        """Takes the Radio holding the lease, the plan, the seconds
        without a scan after which iterating raises TimeoutError (None:
        SPECTRUM_TIMEOUT), and whether the network checks run and report
        on standard error (`checks`)."""
        self.radio, self.plan, self.checks = radio, plan, checks
        self.timeout = SPECTRUM_TIMEOUT if timeout is None else timeout
        self.blocks = Blocks(plan.los, plan.rate, plan.counts)
        self.socket, self.receiver, self.undo = None, None, []

    def __enter__(self):
        """The scan set up: the plan's settings for the board's FFT and
        the SDR's MTU, the receive rate checked against the plan's, the
        bands' LOs tuned (fast-lock profiles for two or more), a socket on
        a port of this computer that the system chooses, slot 3 sending to
        it from the board's IPv4 address, the network checked (netcheck),
        the scan started. ValueError for a plan the board cannot run,
        ZesdrError for a request the board refuses, ConnectionError when no
        IPv4 address of the board is known; what was set up is taken down
        again."""
        try:
            self.set_up()
        except BaseException as e:
            self.close(e)
            raise
        return self

    def set_up(self):
        """__enter__'s steps; each that needs undoing is noted in undo."""
        # The settings, from the FFT's size and the SDR's MTU, and the
        # rate, before anything is changed.
        radio, plan = self.radio, self.plan
        sdr_mtu = radio.request("net_get").sdr_mtu
        settings = plan.settings(radio.request("spectrum_get").fft_size, sdr_mtu)
        rate = radio.rx.rate
        if rate != plan.rate:
            raise ValueError(f"the plan is for {plan.rate} Hz, the receiver runs at {rate} Hz: set rx.rate first")

        # The bands: one band is the receive LO as it is, more hop through
        # the fast-lock profiles, band k on profile k.
        if plan.bands == 1:
            radio.rx.lo = plan.los[0]
        for slot, lo in enumerate(plan.los if plan.bands > 1 else ()):
            radio.request("fastlock", slot=slot, hz=lo)

        # The socket, then slot 3 to it, its datagrams taken from the
        # board's address and port alone.
        self.socket = client_socket()
        to_client(radio, self.socket, ZESDR_SPECTRUM_SLOT, ZESDR_SPECTRUM_BOARD_PORT, self.undo)
        self.receiver = Receiver(self.socket, plan.bands, self.timeout)

        # This computer's network checked for the scan's stream before its
        # first datagram (REQ-HOST-004), then the scan.
        if self.checks:
            netcheck.check(radio.board.peer, self.socket, netcheck.NETCHECK_RECEIVE, plan.stream_rate(settings),
                           sdr_mtu)
        radio.request("spectrum_start", **settings)
        self.undo.append(("spectrum_stop", {}))

    def __exit__(self, exc_type, exc, traceback):
        """The scan stopped, slot 3 off, the socket closed."""
        self.close(exc)
        return False

    def close(self, exc=None):
        """Takes down what set_up() did, the last first, and closes the
        socket. A step that fails is raised after the others, or noted on
        `exc`, the exception that ends the block."""
        take_down(self.radio, self.undo, self.socket, exc, "the scan")

    def __iter__(self):
        """The scans, one after another, joined, without end;
        TimeoutError after `timeout` seconds without one."""
        for frames in self.receiver.scans():
            yield Scan(frames[0][1], self.blocks.join(frames))

    def scan(self):
        """The next whole scan, a Scan; TimeoutError after `timeout`
        seconds without one."""
        return next(iter(self))

