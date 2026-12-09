#
# bandplan.py: the spectrum engine's bands planned from frequency ranges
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
# A band plan: the frequency ranges to watch, each a block, turned into the
# spectrum engine's bands (ARCH-027): their LOs, the bins each keeps and the
# scan's timing. Plain Python, no NumPy and no connection: a plan is made and
# refused before a board is touched.
#
#     plan = BandPlan.covering([(1164e6, 1215e6)], rate=61.44e6)
#     plan.los                   [1166460000, 1212540000]
#     plan.settings(13)          spectrum_start's fields at N = 13
#
# The rule: a band keeps its middle bins, an eighth of them left out at
# each edge, where the chip's filters roll off; the bins kept span 3/4 of
# the rate (46.08 MHz at 61.44 MSPS, bins 1024 to 7167 of 8192), and the
# LOs of a block lie that far apart, a whole number of bins and of Hz, so
# that its bands lie end to end on one grid (the spectrum engine's page,
# "How the bands are joined"). A block takes as many bands as cover its
# range, centred on it. The bands of every block are at most the chip's
# eight fast-lock profiles, each LO within the AD9361's, and no two blocks'
# bands overlap; a plan that does not meet these is refused, its bands
# counted before any is laid, so that a range of any size is refused at
# once. The words and limits shared with the command line are words.py's;
# the plan's numbers, which zesdr-play shares, are the shared constants'
# (ARCH-098), and the named bands bands.py's (ARCH-120).

import math
import numbers
from dataclasses import dataclass

from .words import (NET_IP_UDP_SIZE, REQUEST_FIELD_MAX, SPECTRUM_BLOCKS_MAX,
                    SPECTRUM_DATAGRAM_HEADER, SPECTRUM_WIDTH_FULL)
from .bands import load
from .zesdr_constants import (ZESDR_BAND_PLAN_BANDS, ZESDR_BAND_PLAN_DELAY, ZESDR_BAND_PLAN_EDGE_DIVISOR,
                              ZESDR_RADIO_LO_MAX, ZESDR_RADIO_LO_MIN)

BANDPLAN_BLOCK_BINS = 512              # Bins a datagram at most without the SDR's MTU: 1052 bytes, in 1500.
BANDPLAN_BITS = 8                      # Bits in a byte, a bin's width in bytes.
BANDPLAN_MHZ = 1e6                     # Hz in a MHz, as the reasons write frequencies.
BANDPLAN_COUNT_SHOWN = 1000            # A count of bands a reason writes in full, at most.
BANDPLAN_VALUE_SHOWN = 40              # Characters of a value refused that a reason writes, at most.


@dataclass(frozen=True)
class Block:
    """A range of the plan: its `name`, its `start` and `stop` in Hz as
    asked, and its bands' `los` in Hz, in rising order."""
    name: str
    start: float
    stop: float
    los: tuple


def finite(value, what):
    """`value`, a real number, as a finite float; ValueError naming
    `what` for a truth, a value that is no real number (a text among
    them), or one that is not finite or too large for a float."""
    try:
        number = float(value) if isinstance(value, numbers.Real) else math.nan
    except OverflowError:
        number = math.nan
    if isinstance(value, bool) or not math.isfinite(number):
        raise ValueError(f"{what}: {value!r:.{BANDPLAN_VALUE_SHOWN}} is no finite number")
    return number


def whole_hz(value, what):
    """`value` in whole Hz, above 0; ValueError naming `what` for a
    truth, a value that is no finite number, a fraction of a Hz or a
    value of 0 or less."""
    finite(value, what)
    hz = round(value)
    if hz != value or hz <= 0:
        raise ValueError(f"{what}: {value} Hz is no whole number of Hz above 0")
    return hz


def samples(value, what, low=0):
    """`value`, a count of samples from `low` to REQUEST_FIELD_MAX;
    ValueError naming `what` otherwise, a truth among it."""
    if isinstance(value, bool) or not isinstance(value, int) or not low <= value <= REQUEST_FIELD_MAX:
        raise ValueError(f"{what}: {value!r} is no count of samples from {low} to {REQUEST_FIELD_MAX}")
    return value


def bands(count):
    """A count of bands as the reasons write it: beyond a scan's many,
    only that it is."""
    return str(count) if count <= BANDPLAN_COUNT_SHOWN else f"more than {BANDPLAN_COUNT_SHOWN}"


def mhz(hz):
    """`hz` in MHz, as the reasons write it."""
    return f"{hz / BANDPLAN_MHZ:g}"


class BandPlan:
    """The spectrum engine's bands for a set of ranges: `rate` (Hz),
    `span` (Hz each band keeps), `blocks` (Block, one per range), `los`
    (every band's LO, block after block), `counts` (bands per block),
    `bands` (their number), and the scan's `dwell` (None: one frame after
    the delay), `delay` and `scan_wait`, in samples. Made by covering()
    or preset()."""

    def __init__(self, rate, span, blocks, dwell, delay, scan_wait):
        """Takes what covering() computed."""
        self.rate, self.span, self.blocks = rate, span, tuple(blocks)
        self.dwell, self.delay, self.scan_wait = dwell, delay, scan_wait
        self.los = [lo for block in self.blocks for lo in block.los]
        self.counts = [len(block.los) for block in self.blocks]
        self.bands = len(self.los)

    @classmethod
    def covering(cls, ranges, rate, *, names=None, dwell=None, delay=ZESDR_BAND_PLAN_DELAY, scan_wait=0):
        """The plan whose bands cover `ranges`, [(start, stop), ...] in Hz,
        each a block, at the sample rate `rate` in Hz; `names`, one per
        range, name the blocks (by default, or for a None, their ranges in
        MHz). `dwell`, `delay` and `scan_wait` are the scan's, in samples
        (the spectrum engine's page). ValueError, saying why, for a plan
        that cannot be met: no range, a value that is no finite number, a
        range empty or reversed, a rate whose span is no whole number of
        Hz, more bands than ZESDR_BAND_PLAN_BANDS, an LO outside the AD9361's, two
        blocks whose bands overlap, a count of samples out of its range."""
        rate = whole_hz(rate, "the rate")
        span = cls.span_of(rate)
        ranges, names = cls.checked(ranges, names)

        # The bands each range needs, counted before any LO is laid.
        counts = [math.ceil((stop - start) / span) for start, stop in ranges]
        if sum(counts) > ZESDR_BAND_PLAN_BANDS:
            each = ", ".join(f"{name} {bands(count)}" for name, count in zip(names, counts))
            raise ValueError(f"the ranges need {bands(sum(counts))} bands of {mhz(span)} MHz ({each}), and a scan has "
                             f"{ZESDR_BAND_PLAN_BANDS} at most, the chip's fast-lock profiles: narrow the ranges or raise "
                             f"the rate")

        # The blocks, their LOs within the chip's, apart from each other.
        blocks = [Block(name, start, stop, cls.los_of(start, stop, span, count))
                  for name, (start, stop), count in zip(names, ranges, counts)]
        plan = cls(rate, span, blocks, None if dwell is None else samples(dwell, "the dwell", 1),
                   samples(delay, "the delay"), samples(scan_wait, "the scan wait"))
        plan.check_los()
        plan.check_apart()
        return plan

    @staticmethod
    def span_of(rate):
        """The Hz a band keeps at the sample rate `rate`, whole Hz: 3/4 of
        it, a whole number of Hz; ValueError otherwise."""
        kept = ZESDR_BAND_PLAN_EDGE_DIVISOR - 2
        if rate * kept % ZESDR_BAND_PLAN_EDGE_DIVISOR:
            raise ValueError(f"the rate: {rate} Hz keeps no whole number of Hz in a band; a multiple of "
                             f"{ZESDR_BAND_PLAN_EDGE_DIVISOR // math.gcd(kept, ZESDR_BAND_PLAN_EDGE_DIVISOR)} Hz does")
        return rate * kept // ZESDR_BAND_PLAN_EDGE_DIVISOR

    @staticmethod
    def checked(ranges, names):
        """`ranges` as finite floats and their names (the default for a
        None), each range checked; ValueError for none, a name missing, a
        value that is no finite number, a range empty or reversed."""
        ranges = [(finite(start, "a range's start"), finite(stop, "a range's stop")) for start, stop in ranges]
        names = list(names) if names is not None else [None] * len(ranges)
        if not ranges or len(names) != len(ranges):
            raise ValueError("a plan needs a range at least, and a name or None for each")
        names = [name or f"{mhz(a)} to {mhz(b)} MHz" for name, (a, b) in zip(names, ranges)]
        for name, (start, stop) in zip(names, ranges):
            if not 0 < start < stop:
                raise ValueError(f"{name}: {mhz(start)} to {mhz(stop)} MHz is no range: its start must lie above 0 "
                                 f"and below its stop")
        return ranges, names

    @classmethod
    def preset(cls, name, rate, bands=None, **scan):
        """The named band `name` of `bands` (bands.load()'s, the shipped
        and the user's, by default) at `rate`, its blocks this plan's,
        with the scan's settings `scan` as covering() takes them.
        ValueError for a name that is no band, or a plan that cannot be
        met; Refused for a bands file refused."""
        blocks = (bands or load()).blocks(name)
        return cls.covering([(b.start, b.stop) for b in blocks], rate, names=[b.name for b in blocks], **scan)

    @staticmethod
    def los_of(start, stop, span, count):
        """The `count` LOs of a block from `start` to `stop` Hz, `span`
        apart, centred on it, in whole Hz."""
        first = round((start + stop) / 2 - (count - 1) * span / 2)
        return tuple(first + k * span for k in range(count))

    def check_los(self):
        """ValueError naming the block of an LO outside the AD9361's,
        ZESDR_RADIO_LO_MIN to ZESDR_RADIO_LO_MAX."""
        low, high = ZESDR_RADIO_LO_MIN, ZESDR_RADIO_LO_MAX
        for block in self.blocks:
            outside = [lo for lo in block.los if not low <= lo <= high]
            if outside:
                raise ValueError(f"{block.name}: a band's LO at {mhz(outside[0])} MHz lies outside the AD9361's "
                                 f"{mhz(low)} to {mhz(high)} MHz")

    def check_apart(self):
        """ValueError naming two blocks whose bands overlap, as laid."""
        laid = sorted(zip(self.reach(), (b.name for b in self.blocks)))
        for ((low, high), name), ((next_low, next_high), other) in zip(laid, laid[1:]):
            if next_low < high:
                raise ValueError(f"{name} and {other} overlap once laid in bands of {mhz(self.span)} MHz "
                                 f"({mhz(low)} to {mhz(high)} and {mhz(next_low)} to {mhz(next_high)} MHz): "
                                 f"make them one range")

    def reach(self):
        """Each block's reach in Hz, [(low, high), ...]: from its first
        band's lowest bin kept to its last band's highest."""
        return [(b.los[0] - self.span / 2, b.los[-1] + self.span / 2) for b in self.blocks]

    def settings(self, fft_size, sdr_mtu=None):
        """spectrum_start's fields for an FFT of 2^`fft_size` points, as
        spectrum_get reports it: the bands, the dwell, the delay (0 for one
        band, which does not hop), the scan wait, and the blocks: the bins
        kept, from an eighth of the points on, each its whole value, in
        as few datagrams as fit slot 3's payload at the SDR's MTU
        `sdr_mtu` (net_get's; None: BANDPLAN_BLOCK_BINS bins a datagram).
        ValueError for a dwell that holds no frame after the delay, or an
        MTU that holds too few bins."""
        points = 2**fft_size
        start = points // ZESDR_BAND_PLAN_EDGE_DIVISOR
        count = self.blocks_of(points - 2 * start, sdr_mtu)
        delay = 0 if self.bands == 1 else self.delay
        dwell = self.dwell or delay + points
        if dwell < delay + points:
            raise ValueError(f"a dwell of {dwell} samples holds no frame of {points} after the delay of {delay}")
        return dict(bands=self.bands, dwell=dwell, delay=delay, scan_wait=self.scan_wait,
                    blocks=dict(start=start, size=(points - 2 * start) // count, count=count,
                                width=SPECTRUM_WIDTH_FULL))

    @staticmethod
    def blocks_of(kept, sdr_mtu):
        """The fewest datagrams that carry `kept` bins in equal blocks, each
        within slot 3's payload at the SDR's MTU `sdr_mtu` (None:
        BANDPLAN_BLOCK_BINS bins each). ValueError when it takes more than
        SPECTRUM_BLOCKS_MAX."""
        payload = None if sdr_mtu is None else sdr_mtu - NET_IP_UDP_SIZE - SPECTRUM_DATAGRAM_HEADER
        fit = BANDPLAN_BLOCK_BINS if payload is None else payload // (SPECTRUM_WIDTH_FULL // BANDPLAN_BITS)
        count = next((c for c in range(1, kept + 1) if kept % c == 0 and kept // c <= fit), None)
        if count is None or count > SPECTRUM_BLOCKS_MAX:
            raise ValueError(f"an SDR MTU of {sdr_mtu} bytes carries {kept} bins in no more than "
                             f"{SPECTRUM_BLOCKS_MAX} datagrams")
        return count

    def stream_rate(self, settings):
        """The bytes a second of the scan of `settings` (as settings()
        gives them) at the plan's rate: its datagrams' payloads."""
        blocks = settings["blocks"]
        datagram = SPECTRUM_DATAGRAM_HEADER + blocks["size"] * blocks["width"] // BANDPLAN_BITS
        samples = self.bands * settings["dwell"] + settings["scan_wait"]
        return self.rate * self.bands * blocks["count"] * datagram / samples
