#!/usr/bin/env python3
#
# waterfall.py: a take that zesdr-play recorded, of the spectrum engine's
# scans or of the downmixers' samples, drawn as one waterfall, a PNG or BMP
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
# Draws a take that zesdr-play recorded, offline and from the take alone
# (ARCH-123, ARCH-124): given its prefix (-p, --prefix, as zesdr-play names its
# files), it reads PREFIX.json, the take's description, and the take's records,
# PREFIX.spectra by zesdr-play's name for them or the sc16 files the
# description names, and nothing else; it reaches no board, opens no socket and
# reads no settings file. The description's `source` says the take's kind:
# `spectrum`, the spectrum engine's scans in PREFIX.spectra, or `downmix`, the
# downmixers' samples in sc16 files. It holds all the waterfall draws by, as
# zesdr-play wrote it when it set the radio up itself; a take of spectra
# without a plan is refused.
#
# What the take claims is checked before a record or a sample is read,
# whoever wrote it: every field of the description in its type and range,
# and the files' sizes the records or samples it claims; a record's band
# and settings as it is read. The record is read by its description,
# tools/zesdr-play/format.py (FMT-001). Python's integers do not wrap, and
# every figure is bounded before NumPy takes it.
#
# A take of spectra: band 0's spectrum and the next bands' in turn, in the
# file's order, by the rule the library's receiver takes datagrams by
# (zesdr_client.spectrum's ScanAssembler); a scan with a band missing or
# out of turn is dropped and counted. Each scan is joined by the library's
# one join (Blocks, each block's bands on their own, each frequency from
# the band whose LO is nearest), its values in dB by packets.to_db(), and
# drawn as a row, the scans in their order.
#
# A take of the downmixers: each stream read from its file, or from its
# channel of the multiplexed one, at its own rate (a stream interpolated
# to a common rate taken at every interpolated-th sample, which is the
# stream's own); one bin width for every stream (--bin, else the slowest
# stream's rate / WATERFALL_FFT_DEFAULT), so that a stream's FFT is its
# rate / the bin width points, a power of two, Hann-windowed, by scipy.fft
# on every core; the take's time cut into as many rows as the picture
# holds (--rows), each the average power of the whole FFTs of its slice.
# A block a stream, in the downmixers' order, centred at its centre.
#
# The picture, an 8-bit palette image whose palette is viridis
# (WATERFALL_VIRIDIS_TABLE) and a few colours of its frame: the blocks side by
# side in one line with a clear separator between them, the time from the
# take's start in seconds on the left, the frequencies at the bottom and the
# top, a grid of grey lines over the waterfall (lighter at round frequencies
# and at multiples of a second, or of the round fraction giving a few lines;
# darker between them), the take's signals as bars above the chart in their
# group's colour, from their main lobe's start to its end with their name in
# the middle, in lanes so that no two overlap, their start and end as light
# green lines through the whole chart, a colour bar, and the take's figures.
#
# The picture's file is made new, never written over: -o, --output, else
# PREFIX.png; its suffix, .png or .bmp, gives its format (Pillow's save()
# takes it from the name). Its name is the result, on standard output;
# the summary (the picture, what was missed here and in the take) goes to
# standard error under its label, an error under Error, in the tools' one
# style (zesdr_client.report), and with --silent only the errors. Every
# import and the fonts are loaded before the take is read. Exit status: 0
# a picture; 1 too little to draw, or Ctrl-C or SIGTERM (no picture); 2 an
# error (no picture).
#
#   waterfall.py -p build/gnss                    into build/gnss.png
#   waterfall.py -p build/gnss --scans 1000 -o gnss.bmp
#   waterfall.py -p build/gnss-l1 --rows 500

import argparse
import json
import math
import signal
import sys
from collections import namedtuple
from pathlib import Path

# zesdr-play's record's description, in the tools' directory.
WATERFALL_TOOLS = Path(__file__).resolve().parents[1] / "tools"

# The exit statuses (the tool's design).
WATERFALL_EXIT_PICTURE, WATERFALL_EXIT_FEW, WATERFALL_EXIT_ERROR = 0, 1, 2

# Every import before the take is read: one missing ends the tool here.
# The gateware's package is the gateware release's python/bitqan, which
# the environment puts on the import path; its descriptions are read from
# the directory that holds it.
try:
    import numpy as np
    import scipy.fft
    from PIL import Image, ImageDraw, ImageFont
    from scipy.signal.windows import hann

    import bitqan
    from zesdr_client.bandplan import BandPlan, Block
    from zesdr_client.report import ArgumentParser, Style
    from zesdr_client.spectrum import Blocks, ScanAssembler
    from zesdr_client.words import DMX_CHANNELS, DMX_DECIMATIONS, DMX_MIXERS, RADIO_RX_GAIN, REQUEST_FIELD_MAX
    from zesdr_client.zesdr_constants import (ZESDR_BAND_PLAN_BANDS, ZESDR_RADIO_LO_MAX, ZESDR_RADIO_LO_MIN,
                                              ZESDR_WHOLE_HZ_MAX)
    from bitqan.common.format import descriptions
    from bitqan.common.format_reader import reader
    from bitqan.dsp.fixed import N_MAX, N_MIN
    from bitqan.spectrum_engine.packets import NARROW_SHIFT, SPECTRUM_READER
except ImportError as missing:
    # The style's own module may be what is missing: its error line by
    # hand, without colour, in its labels' column (zesdr_client.report's
    # REPORT_LABEL_WIDTH, 12).
    print(f"{'Error':<12}{missing}", file=sys.stderr)
    sys.exit(WATERFALL_EXIT_ERROR)

# The image's height at most, in pixels: a row a scan, every scan's
# records kept until the take is read. A row costs its bins' 16-bit
# values, their dB as float32 and a byte of the picture: 344 KB with
# eight bands of 6144 bins (N = 13), so 4096 rows take about 1.4 GB. A
# row of the downmixers costs its columns' dB as float32 and a byte: 320
# KB with four streams of WATERFALL_FFT_MAX points, so 4096 rows take
# about 1.3 GB.
WATERFALL_HEIGHT_MAX = 4096
WATERFALL_DESCRIPTION_SIZE = 1 << 20    # Bytes of a take's description at most.
WATERFALL_TEXT_MAX = 256                # Characters of a name, a text, a signal's group or name.
WATERFALL_SHOWN = 40                    # Characters of a value refused that a reason writes.
WATERFALL_RECORDS = 4096                # Records read at once.
# The record zesdr-play stores, read by its description.
WATERFALL_SPECTRA = reader(next(f for f in descriptions(Path(bitqan.__file__).parents[1], WATERFALL_TOOLS) if f.name == "spectra"))
WATERFALL_SPECTRA_FIELDS = ("fft_size", "width", "scale", "shift")      # Each record's, the take's.
# The take's loss figures the summary gives, as zesdr-play counts them.
WATERFALL_LOSSES = ("datagrams_lost", "spectra_incomplete", "socket_dropped")
WATERFALL_SUFFIXES = (".png", ".bmp")   # The picture's formats, by its file's suffix.

# A take of the downmixers' samples, as zesdr-play writes one: its
# format's text begins with WATERFALL_SC16, each sample 16-bit I then Q,
# little-endian; its files a file per stream or one multiplexed.
WATERFALL_SC16, WATERFALL_SC16_SAMPLE = "sc16:", np.dtype("<i2")
WATERFALL_SC16_SAMPLE_SIZE = 2 * WATERFALL_SC16_SAMPLE.itemsize       # Bytes of a sample, I and Q.
WATERFALL_DOWNMIX_LAYOUTS = ("streams", "multiplex")
WATERFALL_DOWNMIX_LOSSES = ("frames_lost", "socket_dropped")
# A stream's FFT: the slowest stream's points by default (--bin's
# default), and the points a stream's may have, powers of two.
WATERFALL_FFT_DEFAULT = 1024
WATERFALL_FFT_MIN, WATERFALL_FFT_MAX = 1 << 4, 1 << 14
WATERFALL_FFT_CHUNK = 1024              # FFTs of a row taken at once: 128 MB a copy of complex64 at most.
WATERFALL_RATE_TOLERANCE = 0.05         # Hz a stream's `rate` may lie off, written with one decimal.

WATERFALL_FONT = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
WATERFALL_FONT_BOLD = "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"
WATERFALL_MARGINS = dict(left=120, right=60, bottom=150)   # The top's from the signals' lanes.
WATERFALL_HEADER = 112                            # The top margin's title, figures and legend.
WATERFALL_LANE = 22                               # A lane of signal bars, WATERFALL_BAR of it the bar.
WATERFALL_BAR = 18
WATERFALL_LABELS = 46                             # Below the lanes: the frequencies at the top.
WATERFALL_SEPARATOR = 28                          # Pixels between two blocks.
WATERFALL_REACH = 30                    # Pixels a separator reaches into the margins.
# The header's lines, their y in pixels: the title, the figures, the
# legend's middle, a legend key's side.
WATERFALL_TITLE_Y, WATERFALL_FIGURES_Y, WATERFALL_LEGEND_Y, WATERFALL_KEY = 18, 52, 91, 14
WATERFALL_NAMES_UP = 36                 # Pixels a block's name stands above the chart.
# Below the chart, in pixels: the axis' name, the colour bar's top and its
# range's figures; the colour bar's width at most and its height.
WATERFALL_AXIS_Y, WATERFALL_COLOUR_BAR_Y, WATERFALL_RANGE_Y = 40, 80, 100
WATERFALL_COLOUR_BAR_WIDTH, WATERFALL_COLOUR_BAR_HEIGHT = 600, 14

# viridis, the colour map (CC0) as Matplotlib publishes it, 256 colours:
# 248 of them at even steps from its first to its last, colour k
# Matplotlib's round(k * 255 / 247), each channel rounded to 8 bits; RGB in
# hex. With the frame's 8 they are the one palette of every picture.
WATERFALL_VIRIDIS_TABLE = (
    "440154 440256 450457 450559 46075a 46085c 460a5d 460b5e 470d60 470e61 471063 471164",
    "471365 481467 481668 481769 481a6c 481b6d 481c6e 481d6f 481f70 482071 482173 482374",
    "482475 482576 482677 482878 482979 472a7a 472c7a 472d7b 472e7c 472f7d 46307e 46327e",
    "46337f 463480 453581 453781 453882 443983 443a83 443b84 433d84 433e85 423f85 424186",
    "414287 414487 404588 404688 3f4788 3f4889 3e4989 3e4a89 3e4c8a 3d4d8a 3d4e8a 3c4f8a",
    "3c508b 3b518b 3b528b 3a538b 3a548c 39558c 39568c 38588c 38598c 375a8c 375b8d 365c8d",
    "365d8d 355e8d 355f8d 34608d 34618d 33628d 32648e 32658e 31668e 31678e 31688e 30698e",
    "306a8e 2f6b8e 2f6c8e 2e6d8e 2e6e8e 2e6f8e 2d708e 2d718e 2c718e 2c728e 2c738e 2b748e",
    "2b758e 2a768e 2a778e 2a788e 29798e 297a8e 297b8e 287c8e 287d8e 277e8e 277f8e 27808e",
    "26818e 26828e 25838e 25848e 25858e 24868e 24878e 23888e 23898e 238a8d 228b8d 228c8d",
    "228d8d 218e8d 218f8d 21908d 21918c 20928c 20928c 20938c 1f948c 1f958b 1f968b 1f978b",
    "1f988b 1f998a 1f9a8a 1e9b8a 1e9c89 1e9d89 1f9e89 1fa088 1fa188 1fa187 1fa287 20a386",
    "20a486 21a585 21a685 22a785 22a884 23a983 24aa83 25ab82 25ac82 26ad81 27ad81 28ae80",
    "29af7f 2ab07f 2cb17e 2db27d 2eb37c 2fb47c 31b57b 32b67a 34b679 35b779 37b878 38b977",
    "3aba76 3bbb75 3fbc73 40bd72 42be71 44bf70 46c06f 48c16e 4ac16d 4cc26c 4ec36b 50c46a",
    "52c569 54c568 56c667 58c765 5ac864 5cc863 5ec962 60ca60 63cb5f 65cb5e 67cc5c 69cd5b",
    "6ccd5a 6ece58 70cf57 73d056 75d054 77d153 7ad151 7cd250 7fd34e 84d44b 86d549 89d548",
    "8bd646 8ed645 90d743 93d741 95d840 98d83e 9bd93c 9dd93b a0da39 a2da37 a5db36 a8db34",
    "aadc32 addc30 b0dd2f b2dd2d b5de2b b8de29 bade28 bddf26 c0df25 c2df23 c5e021 c8e020",
    "cae11f cde11d d0e11c d2e21b d8e219 dae319 dde318 dfe318 e2e418 e5e419 e7e419 eae51a",
    "ece51b efe51c f1e51d f4e61e f6e620 f8e621 fbe723 fde725",
)
WATERFALL_VIRIDIS = [tuple(bytes.fromhex(rgb)) for rgb in " ".join(WATERFALL_VIRIDIS_TABLE).split()]

# The one palette of every picture: viridis, then the frame's 8 colours
# (the background, the separators, the grid's greys, the signals' edges, the
# text). A group's bar takes a viridis colour (group_colours()); what a
# margin draws in other colours, a letter's edge, takes the nearest of
# them (draw_margin()).
WATERFALL_BACKGROUND, WATERFALL_SEPARATOR_FILL, WATERFALL_LINE = (13, 17, 23), (33, 38, 45), (240, 246, 252)
WATERFALL_GRID_MAJOR, WATERFALL_GRID_MINOR = (176, 182, 190), (96, 102, 110)    # The grid's two greys.
WATERFALL_EDGE = (144, 238, 144)                  # A signal's start and end: light green.
WATERFALL_TEXT, WATERFALL_MUTED = (230, 237, 243), (139, 148, 158)
# A colour's relative luminance as WCAG 2 defines it: sRGB's transfer curve
# taken out (linear below WATERFALL_SRGB_KNEE, a power above), then BT.709's
# weights; a contrast ratio adds WATERFALL_WCAG_FLARE to both luminances.
WATERFALL_SRGB_KNEE, WATERFALL_SRGB_SLOPE, WATERFALL_SRGB_OFFSET, WATERFALL_SRGB_POWER = 0.04045, 12.92, 0.055, 2.4
WATERFALL_WCAG_WEIGHTS, WATERFALL_WCAG_FLARE = (0.2126, 0.7152, 0.0722), 0.05

def lanes(ranges, signals):
    """The `signals` (the take's signals: (group, name, centre, half
    width) in Hz) within `ranges` ([(low MHz, high MHz), ...]), each cut
    to its range, put in lanes: ([(group, signal, low, high, lane), ...]
    in MHz, the number of lanes). In a lane no two overlap; each takes
    the first lane where it fits, from the lowest start on."""
    found = []
    for constellation, name, centre_hz, half_hz in signals:
        centre, half = centre_hz / 1e6, half_hz / 1e6
        for lo, hi in ranges:
            a, b = max(centre - half, lo), min(centre + half, hi)
            if a < b:
                found.append((constellation, name, a, b))
                break
    ends, out = [], []
    for constellation, name, a, b in sorted(found, key=lambda s: (s[2], s[3])):
        lane = next((k for k, end in enumerate(ends) if end <= a), len(ends))
        if lane == len(ends):
            ends.append(b)
        ends[lane] = b
        out.append((constellation, name, a, b, lane))
    return out, len(ends)


def top_height(count):
    """The top margin's height with `count` lanes of signal bars."""
    return WATERFALL_HEADER + count * WATERFALL_LANE + WATERFALL_LABELS


def ranges_of(plan):
    """Each block's reach in MHz, as the plan lays its bands: where
    signals are looked for, and what sets the lanes."""
    return [(low / 1e6, high / 1e6) for low, high in plan.reach()]


# The take, checked before a record is read ---------------------------------

class Refused(ValueError):
    """A take refused: the field that fails, and why."""

    def __init__(self, field, reason):
        """The field's path in the description (plan.blocks[1].stop) or
        the records' file, and the reason."""
        super().__init__(f"{field}: {reason}")


def shown(value):
    """`value` as a reason writes it, cut to WATERFALL_SHOWN characters."""
    return f"{value!r:.{WATERFALL_SHOWN}}"


def whole(value, field, low, high):
    """`value`, a whole number from `low` to `high`; Refused naming
    `field` for anything else, a truth or a fraction among it."""
    if isinstance(value, bool) or not isinstance(value, int) or not low <= value <= high:
        raise Refused(field, f"{shown(value)} is no whole number from {low} to {high}")
    return value


def text(value, field, none=False):
    """`value`, a text of 1 to WATERFALL_TEXT_MAX characters, or None
    where `none`; Refused naming `field` otherwise."""
    if value is None and none:
        return None
    if not isinstance(value, str) or not 0 < len(value) <= WATERFALL_TEXT_MAX:
        raise Refused(field, f"{shown(value)} is no text of 1 to {WATERFALL_TEXT_MAX} characters")
    return value


def table(value, field, keys):
    """`value`, an object holding every one of `keys`; Refused naming
    `field`, or the key missing, otherwise."""
    if not isinstance(value, dict):
        raise Refused(field, f"{shown(value)} is no object")
    for key in keys:
        if key not in value:
            raise Refused(f"{field}.{key}", "is missing")
    return value


def array(value, field, low, high):
    """`value`, an array of `low` to `high` items; Refused naming `field`
    otherwise."""
    if not isinstance(value, list) or not low <= len(value) <= high:
        raise Refused(field, f"{shown(value)} is no array of {low} to {high} items")
    return value


def gain(value, field):
    """`value`, a gain in whole dB within RADIO_RX_GAIN, an integer or a
    number whose fraction is 0 (40.0); Refused naming `field` otherwise."""
    low, high = RADIO_RX_GAIN
    if isinstance(value, float) and math.isfinite(value) and value == int(value):
        value = int(value)
    return whole(value, field, low, high)


def plan_of(claimed):
    """The take's plan (`claimed`, its description) as the library's
    BandPlan, with the scan's timing: the rate whole Hz whose bands keep
    whole Hz, one to ZESDR_BAND_PLAN_BANDS bands, each LO within the
    AD9361's, the blocks' bands adding up to the plan's and each block's
    range within its bands' reach. Refused naming the field."""
    # The rate, the span each band keeps at it, and the bands' LOs.
    if "plan" not in claimed:
        raise Refused("plan", "is missing: the take holds no plan, as when another client set the scan up; "
                              "record it with zesdr-play's [server] and [spectrum]")
    plan = table(claimed["plan"], "plan", ("rate", "bands", "blocks"))
    rate = whole(plan["rate"], "plan.rate", 1, REQUEST_FIELD_MAX)
    try:
        span = BandPlan.span_of(rate)
    except ValueError as e:
        raise Refused("plan.rate", str(e)) from None
    los = array(plan["bands"], "plan.bands", 1, ZESDR_BAND_PLAN_BANDS)
    for k, lo in enumerate(los):
        whole(lo, f"plan.bands[{k}]", ZESDR_RADIO_LO_MIN, ZESDR_RADIO_LO_MAX)

    # The blocks, each its bands in turn, its range within their reach.
    blocks, first = [], 0
    for k, block in enumerate(array(plan["blocks"], "plan.blocks", 1, len(los))):
        field = f"plan.blocks[{k}]"
        table(block, field, ("name", "text", "start", "stop", "bands"))
        name = text(block["name"], f"{field}.name")
        text(block["text"], f"{field}.text", none=True)
        start = whole(block["start"], f"{field}.start", 1, ZESDR_WHOLE_HZ_MAX)
        stop = whole(block["stop"], f"{field}.stop", start + 1, ZESDR_WHOLE_HZ_MAX)
        count = whole(block["bands"], f"{field}.bands", 1, len(los) - first)
        mine = tuple(los[first:first + count])
        if 2 * start < 2 * mine[0] - span or 2 * stop > 2 * mine[-1] + span:
            raise Refused(field, f"{start} to {stop} Hz lies beyond its bands' reach, "
                                 f"{mine[0] - span / 2:.0f} to {mine[-1] + span / 2:.0f} Hz")
        blocks.append(Block(name, start, stop, mine))
        first += count
    if first != len(los):
        raise Refused("plan.blocks", f"their bands add up to {first}, the plan has {len(los)}")

    # The scan's timing, in samples.
    scan = table(claimed.get("scan"), "scan", ("dwell", "delay", "scan_wait"))
    return BandPlan(rate, span, blocks, whole(scan["dwell"], "scan.dwell", 1, REQUEST_FIELD_MAX),
                    whole(scan["delay"], "scan.delay", 0, REQUEST_FIELD_MAX),
                    whole(scan["scan_wait"], "scan.scan_wait", 0, REQUEST_FIELD_MAX))


def signals_of(claimed):
    """The take's signals, [(group, name, centre, half width), ...] in
    Hz, each a text and whole Hz above 0; Refused naming the field."""
    signals = []
    for k, one in enumerate(array(claimed.get("signals"), "signals", 0, sys.maxsize)):
        field = f"signals[{k}]"
        table(one, field, ("group", "name", "centre", "half_width"))
        signals.append((text(one["group"], f"{field}.group"), text(one["name"], f"{field}.name"),
                        whole(one["centre"], f"{field}.centre", 1, ZESDR_WHOLE_HZ_MAX),
                        whole(one["half_width"], f"{field}.half_width", 1, ZESDR_WHOLE_HZ_MAX)))
    return tuple(signals)


def spectra_of(claimed):
    """The records' settings the take claims: {fft_size, width, scale,
    shift, first_bin, bins, spectra}, each in its range: an FFT size the
    engine sends, a width, scale and shift the format has, the bins inside
    the spectrum, `record_bytes` the record of `bins` bins. Refused naming
    the field."""
    if claimed.get("format") != "spectra":
        raise Refused("format", f"{shown(claimed.get('format'))} is no take of spectra, \"spectra\"")
    table(claimed, "the description", ("fft_size", "width", "scale", "shift", "first_bin", "bins",
                                       "record_bytes", "spectra"))

    # The spectrum's settings, as the format has them.
    fft_size = whole(claimed["fft_size"], "fft_size", N_MIN, N_MAX)
    widths, scales = vars(WATERFALL_SPECTRA.values.width).values(), vars(WATERFALL_SPECTRA.values.scale).values()
    if claimed["width"] not in widths or isinstance(claimed["width"], bool):
        raise Refused("width", f"{shown(claimed['width'])} is none of {sorted(widths)}")
    if claimed["scale"] not in scales or isinstance(claimed["scale"], bool):
        raise Refused("scale", f"{shown(claimed['scale'])} is none of {sorted(scales)}")
    shift = whole(claimed["shift"], "shift", 0, SPECTRUM_READER.constants["shift_max"])

    # The span, and the record of its bins.
    first_bin = whole(claimed["first_bin"], "first_bin", 0, 2**fft_size - 1)
    bins = whole(claimed["bins"], "bins", 1, 2**fft_size - first_bin)
    record = WATERFALL_SPECTRA.header.size + WATERFALL_SPECTRA.bin.size * bins
    if claimed["record_bytes"] != record or isinstance(claimed["record_bytes"], bool):
        raise Refused("record_bytes", f"{shown(claimed['record_bytes'])}, not {record}, the record of {bins} bins")
    spectra = whole(claimed["spectra"], "spectra", 0, sys.maxsize)
    return dict(fft_size=fft_size, width=claimed["width"], scale=claimed["scale"], shift=shift,
                first_bin=first_bin, bins=bins, spectra=spectra)


def losses_of(claimed, names):
    """The take's own loss figures (`names`, each a whole number from 0)
    and how it `ended`, a text; Refused naming the field."""
    losses = {name: whole(claimed.get(name), name, 0, sys.maxsize) for name in names}
    losses["ended"] = text(claimed.get("ended"), "ended")
    return losses


def described(prefix):
    """The description of the take of `prefix`, PREFIX.json: (its path,
    its object), one JSON object of a bounded size. OSError for a file
    that cannot be read, Refused for one that is no such object."""
    path = Path(f"{prefix}.json")
    with open(path, "rb") as f:
        data = f.read(WATERFALL_DESCRIPTION_SIZE + 1)
    if len(data) > WATERFALL_DESCRIPTION_SIZE:
        raise Refused(path, f"longer than {WATERFALL_DESCRIPTION_SIZE} bytes")
    try:
        claimed = json.loads(data)
    except (ValueError, RecursionError) as e:
        raise Refused(path, f"no JSON: {e}") from None
    return path, table(claimed, "the description", ())


def take_of(prefix):
    """The take of `prefix`, checked: a SpectraTake or a DownmixTake by
    its description's `source`. OSError for a file that cannot be read,
    Refused for a take that claims what cannot be."""
    path, claimed = described(prefix)
    kinds = {"spectrum": SpectraTake, "downmix": DownmixTake}
    source = claimed.get("source")
    if source not in kinds or isinstance(source, bool):
        raise Refused("source", f"{shown(source)} is no take the waterfall draws, {' or '.join(map(repr, kinds))}")
    return kinds[source](path, claimed)


class SpectraTake:
    """A take of spectra, `PREFIX.json` and `PREFIX.spectra`, checked as
    the tool's design says before a record is read: `plan` (BandPlan),
    `gain` in dB, `bandwidth` in Hz, `signals`, `spectra` (the records'
    settings, spectra_of()), `losses` (losses_of()), `files` (the
    description's and the records' paths). Refused for a take that
    claims what cannot be."""

    def __init__(self, path, claimed):
        """Checks the take whose description, at `path`, is `claimed`."""
        self.files = path, path.with_suffix(".spectra")
        self.spectra = spectra_of(claimed)
        self.plan = plan_of(claimed)
        rx = table(claimed.get("rx"), "rx", ("gain", "bandwidth"))
        self.gain = gain(rx["gain"], "rx.gain")
        self.bandwidth = whole(rx["bandwidth"], "rx.bandwidth", 1, REQUEST_FIELD_MAX)
        self.signals = signals_of(claimed)
        self.losses = losses_of(claimed, WATERFALL_LOSSES)

    def records(self):
        """The records of PREFIX.spectra in the file's order, each a NumPy
        record of the format spectra (`head`, `bins`); the file's size
        checked first, then each record's band and settings as it is read.
        Refused naming the field."""
        # The record by its description, the file its whole records.
        settings = self.spectra
        record = np.dtype([("head", WATERFALL_SPECTRA.header.dtype), ("bins", WATERFALL_SPECTRA.bin.dtype, (settings["bins"],))])
        with open(self.files[1], "rb") as f:
            size = f.seek(0, 2)
            if size != settings["spectra"] * record.itemsize:
                raise Refused(self.files[1], f"{size} bytes, not the {settings['spectra']} records of "
                                             f"{record.itemsize} bytes that spectra claims")
            f.seek(0)

            # The records a chunk at a time, each checked.
            for first in range(0, settings["spectra"], WATERFALL_RECORDS):
                chunk = np.fromfile(f, record, min(WATERFALL_RECORDS, settings["spectra"] - first))
                for k, one in enumerate(chunk, first):
                    head = one["head"]
                    whole(int(head["band"]), f"{self.files[1]}: record {k}: band", 0, self.plan.bands - 1)
                    for name in WATERFALL_SPECTRA_FIELDS:
                        if head[name] != settings[name]:
                            raise Refused(f"{self.files[1]}: record {k}: {name}",
                                          f"{int(head[name])}, not the take's {settings[name]}")
                    yield one


def scans_of(take, limit):
    """The take's whole scans, at most `limit`, by the library's rule
    (ScanAssembler.take): each a list of frames (band, counter, fields,
    first bin, values as carried, an 8-bit bin its byte again); and the
    scans dropped, a band missing or out of turn, the last one that the
    take's end cuts among them. Refused for a record refused, and for a
    scan whose band 0's counter does not follow the scan's before."""
    assembler = ScanAssembler(take.plan.bands)
    fields = {name: take.spectra[name] for name in WATERFALL_SPECTRA_FIELDS}
    narrow = take.spectra["width"] == WATERFALL_SPECTRA.values.width.bits8
    scans = []
    for record in take.records():
        values = record["bins"]["value"] >> NARROW_SHIFT if narrow else record["bins"]["value"].copy()
        scan = assembler.take((int(record["head"]["band"]), int(record["head"]["sample_counter"]), fields,
                               take.spectra["first_bin"], values))
        if scan is not None:
            if scans and scan[0][1] <= scans[-1][0][1]:
                raise Refused(take.files[1], f"scan {len(scans) + 1}'s sample counter, {scan[0][1]}, does not "
                                             f"follow scan {len(scans)}'s, {scans[-1][0][1]}")
            scans.append(scan)
            if len(scans) == limit:
                return scans, assembler.dropped
    return scans, assembler.dropped + (assembler.current is not None)


def rows(scans, blocks):
    """The scans as one line of dB values each, the blocks side by side:
    (the rows, [the block's frequencies, ...])."""
    out, freqs = [], None
    for scan in scans:
        line = blocks.join(scan)
        if freqs is None:
            freqs = [f for f, _ in line]
        out.append(np.concatenate([db for _, db in line]).astype(np.float32))
    return np.array(out), freqs


def counted(counters):
    """The scans' period in samples, the shortest step between their
    counters (Python's integers: a 64-bit counter does not wrap), and the
    scans the counters skip; 0 and 0 without a step forward."""
    steps = [b - a for a, b in zip(counters, counters[1:]) if b > a]
    period = min(steps, default=0)
    missing = round((counters[-1] - counters[0]) / period) + 1 - len(counters) if period else 0
    return period, missing


# The downmixers' take, checked before a sample is read ---------------------

# A stream of a take of the downmixers, as checked: its `name` and `text`,
# its `downmixer`, its `offset` and `centre` in Hz, its `file` (a path),
# its `channel` ("rx1", "rx2"), its `decimation`, `interpolated` (1, or
# the factor zesdr-play interpolated it by), `samples` in its file, and
# `index`, its place in a multiplexed file (0 in a file of its own).
Stream = namedtuple("Stream", "name text downmixer offset centre file channel decimation interpolated samples index")


def gains(value, field):
    """`value`, the receive gain: one gain (gain()) or an array of one per
    channel, two; a tuple of one or two gains. Refused naming `field`."""
    if isinstance(value, list):
        return tuple(gain(g, f"{field}[{k}]") for k, g in enumerate(array(value, field, 2, 2)))
    return (gain(value, field),)


def rx_of(claimed):
    """The take's receive settings, {lo, rate, gain, bandwidth}: the LO
    within the AD9361's, the rate and the bandwidth whole Hz above 0 within
    a request's field, the gain gains(). Refused naming the field."""
    rx = table(claimed.get("rx"), "rx", ("lo", "rate", "gain", "bandwidth"))
    return dict(lo=whole(rx["lo"], "rx.lo", ZESDR_RADIO_LO_MIN, ZESDR_RADIO_LO_MAX),
                rate=whole(rx["rate"], "rx.rate", 1, REQUEST_FIELD_MAX), gain=gains(rx["gain"], "rx.gain"),
                bandwidth=whole(rx["bandwidth"], "rx.bandwidth", 1, REQUEST_FIELD_MAX))


def file_name(value, field, directory):
    """`value`, a file's name in the take's `directory` alone (no path,
    neither . nor ..), as the path there; Refused naming `field`."""
    text(value, field)
    if Path(value).name != value or value in (".", ".."):
        raise Refused(field, f"{shown(value)} is no name of a file beside the take")
    return directory / value


def stream_of(one, field, rx, directory):
    """A stream of the description (`one`, at `field`) as a Stream, each
    key in its range: its downmixer one of DMX_MIXERS, its decimation one
    of DMX_DECIMATIONS, its channel one of DMX_CHANNELS, its offset within
    half the receive rate and its centre the LO's plus it, its `rate` the
    receive rate's interpolated / decimation. Refused naming the field."""
    # Its names, its file and its downmixer's settings.
    table(one, field, ("name", "text", "downmixer", "offset", "centre", "file", "channel", "decimation",
                       "interpolated", "rate", "samples"))
    name, words = text(one["name"], f"{field}.name"), text(one["text"], f"{field}.text")
    path = file_name(one["file"], f"{field}.file", directory)
    downmixer = whole(one["downmixer"], f"{field}.downmixer", 0, DMX_MIXERS - 1)
    if one["channel"] not in DMX_CHANNELS:
        raise Refused(f"{field}.channel", f"{shown(one['channel'])} is none of {', '.join(DMX_CHANNELS)}")
    decimation = one["decimation"]
    if decimation not in DMX_DECIMATIONS or isinstance(decimation, bool):
        raise Refused(f"{field}.decimation", f"{shown(decimation)} is none of {DMX_DECIMATIONS}")

    # Its frequency, the LO's and its offset.
    offset = whole(one["offset"], f"{field}.offset", -(rx["rate"] // 2), rx["rate"] // 2)
    centre = whole(one["centre"], f"{field}.centre", 1, ZESDR_WHOLE_HZ_MAX)
    if centre != rx["lo"] + offset:
        raise Refused(f"{field}.centre", f"{centre}, not rx.lo + offset, {rx['lo'] + offset}")

    # Its rate as written, the receive rate's interpolated / decimation.
    interpolated = whole(one["interpolated"], f"{field}.interpolated", 1, max(DMX_DECIMATIONS))
    rate, written = rx["rate"] * interpolated / decimation, one["rate"]
    if (isinstance(written, bool) or not isinstance(written, (int, float))
            or not abs(written - rate) <= WATERFALL_RATE_TOLERANCE):
        raise Refused(f"{field}.rate", f"{shown(written)}, not rx.rate x interpolated / decimation, {rate:.1f}")
    return Stream(name, words, downmixer, offset, centre, path, one["channel"], decimation, interpolated,
                  whole(one["samples"], f"{field}.samples", 0, sys.maxsize), 0)


class DownmixTake:
    """A take of the downmixers' samples, `PREFIX.json` and its sc16
    files, checked as the tool's design says before a sample is read:
    `rx` (rx_of()), `layout`, `common_rate`, `streams` (Stream, in the
    downmixers' order), `signals`, `losses` (WATERFALL_DOWNMIX_LOSSES and how it
    `ended`). OSError for a file that cannot be read, Refused for a take
    that claims what cannot be."""

    def __init__(self, path, claimed):
        """Checks the take whose description, at `path`, is `claimed`."""
        # Its format, its layout, its receive settings.
        if not isinstance(claimed.get("format"), str) or not claimed["format"].startswith(WATERFALL_SC16):
            raise Refused("format", f"{shown(claimed.get('format'))} is no take of samples, \"{WATERFALL_SC16} ...\"")
        self.layout = claimed.get("layout")
        if self.layout not in WATERFALL_DOWNMIX_LAYOUTS:
            raise Refused("layout", f"{shown(self.layout)} is none of {', '.join(WATERFALL_DOWNMIX_LAYOUTS)}")
        self.common_rate = claimed.get("common_rate")
        if not isinstance(self.common_rate, bool):
            raise Refused("common_rate", f"{shown(self.common_rate)} is neither true nor false")
        self.rx = rx_of(claimed)

        # Its streams, each by itself, then as a whole.
        found = array(claimed.get("streams"), "streams", 1, DMX_MIXERS)
        streams = [stream_of(one, f"streams[{k}]", self.rx, path.parent) for k, one in enumerate(found)]
        self.check_together(streams)
        if self.layout == "multiplex":
            streams = self.multiplexed(found, streams)
        self.check_files(streams)
        self.streams = sorted(streams, key=lambda s: s.downmixer)
        self.signals = signals_of(claimed)
        self.losses = losses_of(claimed, WATERFALL_DOWNMIX_LOSSES)

    def check_together(self, streams):
        """The streams as a whole: each of a downmixer of its own, each
        interpolated by its decimation / the smallest one with a common
        rate (the fastest's), else by 1. Refused naming the field."""
        fastest = min(s.decimation for s in streams)
        seen = set()
        for k, s in enumerate(streams):
            if s.downmixer in seen:
                raise Refused(f"streams[{k}].downmixer", f"{s.downmixer}, a downmixer of a stream before")
            seen.add(s.downmixer)
            factor = s.decimation // fastest if self.common_rate else 1
            if s.interpolated != factor:
                raise Refused(f"streams[{k}].interpolated", f"{s.interpolated}, not {factor} with common_rate "
                                                            f"{str(self.common_rate).lower()}")

    @staticmethod
    def multiplexed(found, streams):
        """The streams of a multiplexed file, each with its `channel_index`
        as its place: one file, one rate, one count of samples, the places
        0 to the streams' count each once. Refused naming the field."""
        places = set()
        for k, (one, s) in enumerate(zip(found, streams)):
            if s.file != streams[0].file:
                raise Refused(f"streams[{k}].file", f"{s.file.name}, not the multiplexed file {streams[0].file.name}")
            if s.decimation // s.interpolated != streams[0].decimation // streams[0].interpolated:
                raise Refused(f"streams[{k}].rate", "not the rate of the multiplexed file's other streams")
            if s.samples != streams[0].samples:
                raise Refused(f"streams[{k}].samples", f"{s.samples}, not the {streams[0].samples} of the "
                                                       f"multiplexed file's other streams")
            index = whole(one.get("channel_index"), f"streams[{k}].channel_index", 0, len(streams) - 1)
            if index in places:
                raise Refused(f"streams[{k}].channel_index", f"{index}, the place of a stream before")
            places.add(index)
        return [s._replace(index=one["channel_index"]) for one, s in zip(found, streams)]

    def check_files(self, streams):
        """Each file's size the samples of its streams claim. OSError for
        a file that cannot be read, Refused naming the file."""
        count = len(streams) if self.layout == "multiplex" else 1
        for s in streams:
            size = s.file.stat().st_size
            if size != s.samples * count * WATERFALL_SC16_SAMPLE_SIZE:
                raise Refused(s.file, f"{size} bytes, not the {s.samples} samples of {count} streams that "
                                      f"samples claims")

    def samples(self, stream):
        """The samples of `stream` at its own rate, every interpolated-th
        of its file's (zesdr-play's interpolation keeps the stream's own
        sample at each multiple of its factor), as the file's 16-bit I and
        Q, mapped and not read: an array of [I, Q] pairs."""
        count = len(self.streams) if self.layout == "multiplex" else 1
        data = np.memmap(stream.file, WATERFALL_SC16_SAMPLE, "r", shape=(stream.samples, count, 2))
        return data[::stream.interpolated, stream.index]

    def own_rate(self, stream):
        """The rate of `stream` before any interpolation, in Hz."""
        return self.rx["rate"] / stream.decimation


def complex_samples(pairs):
    """16-bit [I, Q] pairs as complex samples (complex64): the one place
    where the take's integers become IQ samples."""
    return pairs[:, 0].astype(np.float32) + 1j * pairs[:, 1].astype(np.float32)


def fft_sizes(take, bin_hz):
    """Each stream's FFT size for the bin width `bin_hz` (None: the
    slowest stream's rate / WATERFALL_FFT_DEFAULT): its rate / the bin
    width, a power of two from WATERFALL_FFT_MIN to WATERFALL_FFT_MAX;
    (the sizes in the streams' order, the bin width). ValueError naming
    --bin and the stream for a width that gives another."""
    if bin_hz is None:
        bin_hz = min(take.own_rate(s) for s in take.streams) / WATERFALL_FFT_DEFAULT
    sizes = []
    for s in take.streams:
        points = take.own_rate(s) / bin_hz
        n = round(points)
        if not (abs(points - n) <= 1e-9 * points and WATERFALL_FFT_MIN <= n <= WATERFALL_FFT_MAX and n & (n - 1) == 0):
            raise ValueError(f"--bin {bin_hz:g}: {s.name}'s rate, {take.own_rate(s):.1f} Hz, gives an FFT of "
                             f"{points:g} points, no power of two from {WATERFALL_FFT_MIN} to {WATERFALL_FFT_MAX}")
        sizes.append(n)
    return sizes, bin_hz


def power_db(pairs, window):
    """The average power of the FFTs of `pairs` (16-bit [I, Q] pairs, a
    whole number of the window's length), Hann-`window`ed, by scipy.fft on
    every core, WATERFALL_FFT_CHUNK FFTs at a time, so that a row of a long
    slice holds no more than a chunk; in dB above |x|² = 1, a tone of
    amplitude A at 20 log10 A; its bins in the order of their frequencies,
    the lowest first."""
    n = len(window)
    total = np.zeros(n)
    for start in range(0, len(pairs), WATERFALL_FFT_CHUNK * n):
        x = complex_samples(pairs[start:start + WATERFALL_FFT_CHUNK * n])
        spectra = scipy.fft.fft(x.reshape(-1, n) * window, axis=-1, workers=-1)
        total += np.sum(np.abs(spectra) ** 2, axis=0)
    power = total / (len(pairs) // n) / np.sum(window) ** 2
    with np.errstate(divide="ignore"):
        return scipy.fft.fftshift(10 * np.log10(power)).astype(np.float32)


def downmix_rows(take, sizes, bin_hz, wanted):
    """The take's spectra on one bin width `bin_hz`, each stream's FFT of
    its `sizes`: its time, the whole FFTs every stream has, cut into
    `wanted` equal slices or, with fewer FFTs, one an FFT; each row the
    average power of its slice's FFTs, every stream over the same time
    (an FFT spans 1 / bin_hz seconds in each). (The rows, [each block's
    frequencies, ...], each row's start in seconds, the FFTs a stream),
    or None for fewer than two FFTs."""
    # The FFTs every stream has, and the rows' bounds in FFTs.
    ffts = min(-(-s.samples // s.interpolated) // n for s, n in zip(take.streams, sizes))
    if ffts < 2:
        return None
    count = min(wanted, ffts)
    bounds = [j * ffts // count for j in range(count + 1)]

    # Each stream's block of every row, then its frequencies.
    data = np.empty((count, sum(sizes)), np.float32)
    freqs, column = [], 0
    for s, n in zip(take.streams, sizes):
        pairs, window = take.samples(s), hann(n, sym=False).astype(np.float32)    # complex64 throughout.
        for j in range(count):
            data[j, column:column + n] = power_db(pairs[bounds[j] * n:bounds[j + 1] * n], window)
        freqs.append(s.centre + (np.arange(n) - n // 2) * bin_hz)
        column += n
    return data, freqs, np.array(bounds[:-1]) / bin_hz, ffts


# The picture ----------------------------------------------------------------

def palette():
    """The 256 colours, the same for every picture: viridis' 248, then the
    frame's 8. {name: index} of the frame's."""
    colours = list(WATERFALL_VIRIDIS)
    index = {}
    for name, colour in (("background", WATERFALL_BACKGROUND), ("separator", WATERFALL_SEPARATOR_FILL), ("line", WATERFALL_LINE),
                         ("major", WATERFALL_GRID_MAJOR), ("minor", WATERFALL_GRID_MINOR), ("edge", WATERFALL_EDGE),
                         ("muted", WATERFALL_MUTED), ("text", WATERFALL_TEXT)):
        index[name] = len(colours)
        colours.append(colour)
    return colours, index


def group_colours(signals):
    """{group: colour} for the groups of `signals` (the take's signals),
    in the order each first appears: viridis' colours at even steps, the
    middle of each of as many equal parts of it as there are groups, so
    that every bar is a colour of the palette and the groups lie as far
    apart in it as their number allows (ARCH-121)."""
    names = list(dict.fromkeys(group for group, _, _, _ in signals))
    return {name: WATERFALL_VIRIDIS[(2 * k + 1) * len(WATERFALL_VIRIDIS) // (2 * len(names))] for k, name in enumerate(names)}


def luminance(colour):
    """The relative luminance of the sRGB `colour` (r, g, b of 0 to 255),
    0 to 1, as WCAG 2 defines it."""
    linear = [c / 255 / WATERFALL_SRGB_SLOPE if c / 255 <= WATERFALL_SRGB_KNEE else ((c / 255 + WATERFALL_SRGB_OFFSET) / (1 + WATERFALL_SRGB_OFFSET)) ** WATERFALL_SRGB_POWER
              for c in colour]
    return sum(w * c for w, c in zip(WATERFALL_WCAG_WEIGHTS, linear))


def contrast(a, b):
    """WCAG 2's contrast ratio of the colours `a` and `b`, 1 to 21."""
    light, dark = sorted((luminance(a), luminance(b)), reverse=True)
    return (light + WATERFALL_WCAG_FLARE) / (dark + WATERFALL_WCAG_FLARE)


def bar_label(colour):
    """The colour of a bar's name on a bar of `colour`: of the
    background's dark and the text's light, the one with the higher
    contrast on it."""
    return max((WATERFALL_BACKGROUND, WATERFALL_TEXT), key=lambda text: contrast(colour, text))


def nice_step(span, lines):
    """A round step (1, 2 or 5 times a power of ten) giving about `lines`
    lines across `span`."""
    raw = span / max(lines, 1)
    power = 10 ** math.floor(math.log10(raw))
    return next(m * power for m in (1, 2, 5, 10) if m * power >= raw)


def fonts():
    """The picture's four fonts: text, small, title and a bar's name.
    OSError naming the font file that cannot be read."""
    def font(path, size):
        """The font file `path` at `size` points."""
        try:
            return ImageFont.truetype(path, size)
        except OSError as e:
            raise OSError(f"the font {path}: {e}") from None
    return dict(text=font(WATERFALL_FONT, 15), small=font(WATERFALL_FONT, 12), title=font(WATERFALL_FONT_BOLD, 22), bar=font(WATERFALL_FONT_BOLD, 12))


class Chart:
    """The picture's layout and its canvas of palette indices: the blocks
    side by side, WATERFALL_SEPARATOR pixels apart, one row per scan, the margins
    around them; the top margin as high as `count` lanes of signal bars
    need. `freqs` are the blocks' frequencies in Hz, a column each."""
    def __init__(self, freqs, rows, count, groups):
        """The canvas for `rows` scans of the blocks `freqs`, the background
        throughout; `count` lanes of signal bars, drawn in their `groups'`
        colours ({group: colour}, group_colours())."""
        self.freqs, self.groups = freqs, groups
        self.left, self.right, self.bottom = (WATERFALL_MARGINS[k] for k in ("left", "right", "bottom"))
        self.top = top_height(count)
        self.height = rows
        self.widths = [len(f) for f in freqs]
        self.columns = sum(self.widths) + WATERFALL_SEPARATOR * (len(self.widths) - 1)
        self.starts = [self.left + sum(self.widths[:k]) + WATERFALL_SEPARATOR * k for k in range(len(self.widths))]
        self.colours, self.index = palette()
        self.canvas = np.full((self.top + rows + self.bottom, self.left + self.columns + self.right),
                              self.index["background"], np.uint8)
        self.area = self.canvas[self.top:self.top + rows]       # The waterfall's rows.

    def column(self, f_mhz):
        """The pixel column of a frequency, or None outside every block."""
        for x0, f in zip(self.starts, self.freqs):
            if f[0] / 1e6 <= f_mhz <= f[-1] / 1e6:
                return x0 + int(round((f_mhz * 1e6 - f[0]) / (f[1] - f[0])))
        return None

    def span(self, lo, hi):
        """The columns from `lo` to `hi` MHz cut to the first block they
        meet, or None."""
        for f in self.freqs:
            a, b = max(lo, f[0] / 1e6), min(hi, f[-1] / 1e6)
            if a <= b:
                return self.column(a), self.column(b)
        return None


def draw_waterfall(chart, data, low, high):
    """The scans' dB values as viridis indices, `low` to `high`, a NaN at
    the bottom of the scale; the separators between the blocks, reaching
    WATERFALL_REACH pixels into the margins."""
    for k, (x0, w) in enumerate(zip(chart.starts, chart.widths)):
        block = data[:, sum(chart.widths[:k]):sum(chart.widths[:k + 1])]
        scaled = np.clip((block - low) / (high - low) * (len(WATERFALL_VIRIDIS) - 1), 0, len(WATERFALL_VIRIDIS) - 1)
        chart.area[:, x0:x0 + w] = np.nan_to_num(scaled, nan=0).astype(np.uint8)
        if k < len(chart.widths) - 1:
            sx, rows = x0 + w, slice(chart.top - WATERFALL_REACH, chart.top + chart.height + WATERFALL_REACH)
            chart.canvas[rows, sx:sx + WATERFALL_SEPARATOR] = chart.index["separator"]
            chart.canvas[rows, [sx, sx + 1, sx + WATERFALL_SEPARATOR - 2, sx + WATERFALL_SEPARATOR - 1]] = chart.index["line"]


def frequency_ticks(chart):
    """The grid's frequencies: [(MHz, column)] at round ones (every 10 MHz,
    5 in a block of 60 MHz or less, and in one of 12 MHz or less the
    round step giving about six lines), and the columns at a fifth of that
    step."""
    ticks, minor = [], []
    for f in chart.freqs:
        lo, hi = f[0] / 1e6, f[-1] / 1e6
        step = 10 if hi - lo > 60 else min(5, nice_step(hi - lo, 6))
        ticks += lines(chart, f, max(1, round(step * 1e6)))
        minor += [c for _, c in lines(chart, f, max(1, round(step * 1e6 / 5)))]
    return ticks, minor


def lines(chart, f, step_hz):
    """[(MHz, column)] of the block of frequencies `f` at every whole
    multiple of `step_hz`, counted in whole Hz, so that no line lies a
    rounding off the block, and kept only where it has a column."""
    first, last = math.ceil(f[0] / step_hz), math.floor(f[-1] / step_hz)
    found = [(k * step_hz / 1e6, chart.column(k * step_hz / 1e6)) for k in range(first, last + 1)]
    return [(mhz, c) for mhz, c in found if c is not None]


def time_rows(times, step, height):
    """[(seconds, row)] every `step` seconds from the take's first scan,
    each at the first row at or after it, within `height` rows."""
    t0 = times - times[0]
    span_s = times[-1] - times[0] if len(times) > 1 else 1.0
    ys = [(t, int(np.searchsorted(t0, t))) for t in np.arange(0, span_s + 1e-9, step)]
    return [(t, y) for t, y in ys if y < height]


def draw_grid(chart, ticks, minor, times, t_step):
    """The grid over the waterfall: a darker grey at the minor frequencies
    and every fifth of `t_step`, then a lighter one at the ticks and every
    `t_step` seconds; the rows of the latter."""
    seconds = time_rows(times, t_step, chart.height)
    for name, cols, ys in (("minor", minor, time_rows(times, t_step / 5, chart.height)),
                           ("major", [c for _, c in ticks], seconds)):
        for c in cols:
            chart.area[:, c] = chart.index[name]
        for _, y in ys:
            for x0, w in zip(chart.starts, chart.widths):
                chart.area[y, x0:x0 + w] = chart.index[name]
    return seconds


def draw_edges(chart, signals):
    """The signals' starts and ends in light green through the waterfall;
    [(constellation, name, first column, last column, lane)] of those in a
    block, for their bars."""
    bars = []
    for constellation, name, lo, hi, lane in signals:
        cols = chart.span(lo, hi)
        if cols is not None:
            bars.append((constellation, name, *cols, lane))
            chart.area[:, list(cols)] = chart.index["edge"]
    return bars


def draw_margin(chart, x, y, w, h, draw_on):
    """A strip of the frame (w x h at x, y) drawn in RGB by draw_on(draw)
    and mapped onto the palette; only what it drew replaces the canvas,
    so the separators stay."""
    strip = Image.new("RGB", (w, h), WATERFALL_BACKGROUND)
    draw_on(ImageDraw.Draw(strip))
    # Each colour drawn takes the palette's nearest, a colour the palette
    # holds its own index (a group's bar among them): PIL's quantize finds
    # a colour through a coarse table, and maps one the palette holds to
    # a neighbour of it (viridis' 93rd to its 90th).
    rgb = np.asarray(strip)
    colours, where = np.unique(rgb.reshape(-1, 3).astype(np.int32), axis=0, return_inverse=True)
    distance = ((colours[:, None, :] - np.asarray(chart.colours, np.int32)[None, :, :]) ** 2).sum(axis=2)
    mapped = distance.argmin(axis=1).astype(np.uint8)[where.reshape(h, w)]
    drawn = rgb != WATERFALL_BACKGROUND
    keep = drawn.any(axis=2)
    chart.canvas[y:y + h, x:x + w][keep] = mapped[keep]


def spectra_figures(take, freqs, period, scans, missing):
    """A take of spectra's figures for the header: the board's scans a second and
    GHz scanned (from the counters' `period`), the blocks' names, the
    scan's timing and the gain, the `scans` drawn and those `missing`."""
    plan = take.plan
    board = plan.rate / period if period else 0.0
    ghz = sum(f[-1] - f[0] + (f[1] - f[0]) for f in freqs) / 1e9
    return (f"{board:.1f} scans/s on the board = {board * ghz:.1f} GHz/s scanned "
            f"({ghz * 1e3:.2f} MHz a scan, {len(freqs)} blocks: {', '.join(b.name for b in plan.blocks)});   "
            f"dwell {plan.dwell}, delay {plan.delay}, scan wait {plan.scan_wait} samples, gain {take.gain} dB;   "
            f"{scans} scans, {missing} scans missing")


def draw_top(d, chart, font, waterfall, bars, ticks):
    """Above the chart: the `waterfall`'s title and figures, the legend,
    the signals' `bars` with their lines down to the chart, the
    frequencies `ticks`; each block's name over its middle where the
    waterfall names them, else the blocks' edges at each separator."""
    left, top = chart.left, chart.top
    # The title, the figures, the legend.
    d.text((left, WATERFALL_TITLE_Y), waterfall.title, font=font["title"], fill=WATERFALL_TEXT)
    d.text((left, WATERFALL_FIGURES_Y), waterfall.figures, font=font["text"], fill=WATERFALL_MUTED)
    x = left
    for constellation, colour in chart.groups.items():
        key_top = WATERFALL_LEGEND_Y - WATERFALL_KEY // 2
        d.rectangle([(x, key_top), (x + WATERFALL_KEY, key_top + WATERFALL_KEY)], fill=colour)
        d.text((x + 20, WATERFALL_LEGEND_Y), constellation, font=font["text"], fill=WATERFALL_TEXT, anchor="lm")
        x += 40 + int(d.textlength(constellation, font=font["text"]))
    if chart.groups:
        d.text((x + 10, WATERFALL_LEGEND_Y), "bars: each signal's main lobe;", font=font["text"], fill=WATERFALL_MUTED, anchor="lm")
        x += 20 + int(d.textlength("bars: each signal's main lobe;", font=font["text"]))
        d.text((x, WATERFALL_LEGEND_Y), "its start and end", font=font["text"], fill=WATERFALL_EDGE, anchor="lm")
    # The bars, each over the green lines from it down to the chart.
    for constellation, name, a, b, lane in bars:
        y = WATERFALL_HEADER + WATERFALL_LANE * lane
        d.line([(a, y), (a, top)], fill=WATERFALL_EDGE)
        d.line([(b, y), (b, top)], fill=WATERFALL_EDGE)
    for constellation, name, a, b, lane in bars:
        y = WATERFALL_HEADER + WATERFALL_LANE * lane
        colour = chart.groups[constellation]
        x0, x1 = (a + 2, b - 2) if b - a >= 4 else ((a + b) // 2, (a + b) // 2)   # A column at least, its middle.
        d.rectangle([(x0, y), (x1, y + WATERFALL_BAR - 1)], fill=colour)
        d.text(((a + b) / 2, y + WATERFALL_BAR / 2), f"{constellation} {name}", font=font["bar"], fill=bar_label(colour),
               anchor="mm")
    # The frequencies, and the blocks' names or each separator's two edges.
    for mhz, c in ticks:
        d.line([(c, top - 6), (c, top - 1)], fill=WATERFALL_MUTED)
        d.text((c, top - 9), f"{mhz:g}", font=font["small"], fill=WATERFALL_MUTED, anchor="md")
    if waterfall.names:
        for x0, f, name in zip(chart.starts, chart.freqs, waterfall.names):
            d.text((x0 + len(f) // 2, top - WATERFALL_NAMES_UP), name, font=font["small"], fill=WATERFALL_TEXT, anchor="md")
        return
    for (x0, f), g in zip(zip(chart.starts, chart.freqs), chart.freqs[1:]):
        d.text((x0 + len(f) + WATERFALL_SEPARATOR // 2, top - WATERFALL_NAMES_UP), f"{f[-1] / 1e6:.1f} | {g[0] / 1e6:.1f} MHz",
               font=font["small"], fill=WATERFALL_TEXT, anchor="md")


def draw_bottom(d, chart, font, ticks, low, high, bar_w, unit):
    """Below the chart: the frequencies `ticks`, the axis' name, the
    colour bar's range in dB, `low` to `high`, over `bar_w` pixels, and
    what 0 dB is, `unit`."""
    for mhz, c in ticks:
        d.line([(c, 0), (c, 5)], fill=WATERFALL_MUTED)
        d.text((c, 9), f"{mhz:g}", font=font["small"], fill=WATERFALL_MUTED, anchor="ma")
    d.text((chart.left + chart.columns / 2, WATERFALL_AXIS_Y), "frequency (MHz)", font=font["text"], fill=WATERFALL_MUTED, anchor="ma")
    d.text((chart.left, WATERFALL_RANGE_Y), f"{low:.0f} dB", font=font["small"], fill=WATERFALL_MUTED, anchor="la")
    d.text((chart.left + bar_w, WATERFALL_RANGE_Y), f"{high:.0f} dB above {unit}", font=font["small"], fill=WATERFALL_MUTED, anchor="ra")


def draw_left(d, chart, font, seconds, decimals):
    """Left of the chart: the time at the rows `seconds`, with `decimals`
    places, and the axis' name."""
    left = chart.left
    for t, y in seconds:
        d.line([(left - 6, y + 10), (left - 1, y + 10)], fill=WATERFALL_MUTED)
        d.text((left - 10, y + 10), f"{t:.{decimals}f} s", font=font["small"], fill=WATERFALL_MUTED, anchor="rm")
    # Its start at the picture's edge, so that the whole name fits: about
    # 60 pixels wide, it would begin outside the picture if centred at 24.
    d.text((6, chart.height / 2 + 10), "time (s)", font=font["text"], fill=WATERFALL_MUTED, anchor="lm")


# What a picture is drawn from, whichever kind of take: `data`, the rows'
# dB values, the blocks side by side; `freqs`, each block's frequencies
# in Hz, a column each; `times`, each row's time in seconds; `title` and
# `figures`, the header's lines; `ranges`, each block's reach in MHz,
# where signals are looked for; `names`, each block's name over it, or
# None for the edges' frequencies at each separator; `unit`, what 0 dB is.
Waterfall = namedtuple("Waterfall", "data freqs times title figures ranges names unit")


def default_db(data):
    """The colours' range from `data`: its finite values' 1st to 99.95th
    percentile, at least 1 dB wide; 0 to 1 without a finite value."""
    finite = data[np.isfinite(data)]
    if not finite.size:
        return 0.0, 1.0
    low, high = float(np.percentile(finite, 1)), float(np.percentile(finite, 99.95))
    return low, max(high, low + 1)


def render(waterfall, signals, font, db):
    """The `waterfall` (Waterfall) as an 8-bit palette picture, with the
    take's `signals`. `font` are the fonts(); the waterfall's ranges are
    where signals are looked for and set the lanes. `db` (low, high) sets
    the colours' range; None: default_db(). Returns the picture."""
    # The layout, from the signals' lanes and the blocks.
    data, times = waterfall.data, waterfall.times
    bars_in_lanes, count = lanes(waterfall.ranges, signals)
    chart = Chart(waterfall.freqs, len(data), count, group_colours(signals))

    # The waterfall, its grid and the signals' edges.
    low, high = db or default_db(data)
    draw_waterfall(chart, data, low, high)
    ticks, minor = frequency_ticks(chart)
    span_s = times[-1] - times[0] if len(times) > 1 else 1.0
    t_step = 1.0 if span_s >= 3 else nice_step(span_s, 6)
    seconds = draw_grid(chart, ticks, minor, times, t_step)
    bars = draw_edges(chart, bars_in_lanes)

    # The frame: the margins' text and marks, then the colour bar of
    # viridis entries themselves.
    bar_w = min(WATERFALL_COLOUR_BAR_WIDTH, chart.columns)
    decimals = max(0, -int(math.floor(math.log10(t_step))))
    width, top, height = chart.canvas.shape[1], chart.top, chart.height
    draw_margin(chart, 0, 0, width, top, lambda d: draw_top(d, chart, font, waterfall, bars, ticks))
    draw_margin(chart, 0, top + height, width, chart.bottom,
                lambda d: draw_bottom(d, chart, font, ticks, low, high, bar_w, waterfall.unit))
    draw_margin(chart, 0, top - 10, chart.left, height + 20, lambda d: draw_left(d, chart, font, seconds, decimals))
    bar_y = top + height + WATERFALL_COLOUR_BAR_Y
    chart.canvas[bar_y:bar_y + WATERFALL_COLOUR_BAR_HEIGHT, chart.left:chart.left + bar_w] = \
        (np.arange(bar_w) * (len(WATERFALL_VIRIDIS) - 1) // (bar_w - 1)).astype(np.uint8)

    # The picture.
    picture = Image.fromarray(chart.canvas, mode="P")
    picture.putpalette([v for c in chart.colours for v in c])
    return picture


def save(picture, out):
    """`picture` into the file `out`, made new by exclusive creation, in
    the format Pillow's save() takes from its suffix (.png, .bmp):
    FileExistsError when it exists; a write that fails, by an OSError or
    anything else, leaves no file and raises on."""
    with open(out, "xb") as f:
        try:
            picture.save(f)
        except BaseException:
            f.close()
            out.unlink()
            raise



# The command line ---------------------------------------------------------

def db_range(text):
    """LOW,HIGH: two finite numbers of dB, the lower first."""
    try:
        low, high = (float(v) for v in text.split(","))
    except ValueError:
        raise argparse.ArgumentTypeError(f"not LOW,HIGH: {text}") from None
    if not (math.isfinite(low) and math.isfinite(high) and low < high):
        raise argparse.ArgumentTypeError(f"not two finite numbers, the lower first: {text}")
    return low, high


def error(text):
    """An error on standard error, in the tools' style, also with
    --silent; WATERFALL_EXIT_ERROR."""
    Style().error(text)
    return WATERFALL_EXIT_ERROR


def count_of(text):
    """A count of scans or rows, 2 at least: argparse's type."""
    try:
        count = int(text)
    except ValueError:
        count = 0
    if count < 2:
        raise argparse.ArgumentTypeError(f"not a whole number from 2: {text}")
    return count


def bin_width(text):
    """A bin width in Hz, a finite number above 0: argparse's type."""
    try:
        width = float(text)
    except ValueError:
        width = 0.0
    if not (math.isfinite(width) and width > 0):
        raise argparse.ArgumentTypeError(f"not a finite number of Hz above 0: {text}")
    return width


def arguments(argv):
    """The command line (argparse exits with 2 and the usage on a wrong
    option): the options, the picture's file among them (`output`)."""
    parser = ArgumentParser(description="A take that zesdr-play recorded, of the spectrum engine's scans or "
                                                 "of the downmixers' samples, drawn as one waterfall (8-bit PNG or "
                                                 "BMP).", allow_abbrev=False)
    parser.add_argument("-p", "--prefix", required=True,
                        help="The take's files' prefix, as zesdr-play named them: PREFIX.json and the files it names.")
    parser.add_argument("-o", "--output", type=Path, metavar="FILE",
                        help="The picture to make, a new file, its format by its suffix, .png or .bmp "
                             "(default: PREFIX.png).")
    parser.add_argument("--scans", type=count_of, metavar="N",
                        help=f"A take of spectra: draws its first N scans (default: all, which must fit a picture "
                             f"{WATERFALL_HEIGHT_MAX} pixels high).")
    parser.add_argument("--rows", type=count_of, metavar="N",
                        help=f"A take of the downmixers: its time cut into N rows (default: as many as a picture "
                             f"{WATERFALL_HEIGHT_MAX} pixels high holds).")
    parser.add_argument("--bin", type=bin_width, metavar="HZ",
                        help=f"A take of the downmixers: the bin width in Hz, each stream's rate / HZ a power of two "
                             f"(default: the slowest stream's rate / {WATERFALL_FFT_DEFAULT}).")
    parser.add_argument("--db", type=db_range, metavar="LOW,HIGH", help="The colours' range in dB, LOW,HIGH (default: from the take).")
    parser.add_argument("--silent", action="store_true", help="Nothing on standard error but errors.")
    args = parser.parse_args(argv)
    args.output = args.output or Path(f"{args.prefix}.png")
    return args


def interrupted(number, frame):
    """SIGINT's and SIGTERM's handler: an interruption, whatever handler
    the process was started with."""
    raise KeyboardInterrupt


def main(argv=None):
    """The command line (`argv`, else sys.argv): the take drawn into
    --output; the exit status (WATERFALL_EXIT_*). Ctrl-C or SIGTERM ends it at once,
    with no picture."""
    args = arguments(argv)
    before = {number: signal.signal(number, interrupted) for number in (signal.SIGINT, signal.SIGTERM)}
    try:
        return draw(args)
    except KeyboardInterrupt:
        Style(silent=args.silent).say("Stopped", "interrupted; no picture")
        return WATERFALL_EXIT_FEW
    finally:
        for number, handler in before.items():
            signal.signal(number, handler)


class TooFew(Exception):
    """A take that holds too little for a picture: why, for the summary."""


def spectra_waterfall(take, args):
    """The take of spectra `take` as a Waterfall, the first `args.scans`
    scans, else as many as fit; and its summary's figures. TooFew for
    fewer than two whole scans, ValueError for --scans too many or a take
    that does not fit, Refused for a record refused."""
    # As many scans read as fit the picture.
    plan = take.plan
    rows_max = WATERFALL_HEIGHT_MAX - top_height(lanes(ranges_of(plan), take.signals)[1]) - WATERFALL_MARGINS["bottom"]
    if args.scans and args.scans > rows_max:
        raise ValueError(f"--scans {args.scans}: a picture of {WATERFALL_HEIGHT_MAX} pixels holds {rows_max} scans")
    scans, dropped = scans_of(take, args.scans or rows_max + 1)
    if len(scans) > rows_max:
        raise ValueError(f"the take's scans do not fit a picture of {WATERFALL_HEIGHT_MAX} pixels, {rows_max} scans: "
                         f"draw its first ones with --scans")
    if len(scans) < 2:
        raise TooFew(f"{len(scans)} whole scans in the take: too few for a picture")

    # The scans joined, a row each, and the figures.
    data, freqs = rows(scans, Blocks(plan.los, plan.rate, plan.counts))
    counters = [scan[0][1] for scan in scans]
    period, missing = counted(counters)
    times = np.array([(c - counters[0]) / plan.rate for c in counters])
    figures = spectra_figures(take, freqs, period, len(scans), missing)
    losses = take.losses
    summary = (f"{len(scans)} scans, {dropped} scans dropped here, {missing} scans missing; the take: "
               f"{losses['datagrams_lost']} datagrams lost, {losses['spectra_incomplete']} spectra incomplete, "
               f"{losses['socket_dropped']} datagrams dropped at the socket, ended: {losses['ended']}")
    return Waterfall(data, freqs, times, "Spectrum engine: one line per scan", figures, ranges_of(plan), None,
                     "|X|² = 1"), summary


def downmix_waterfall(take, args):
    """The take of the downmixers `take` as a Waterfall, its time in
    `args.rows` rows, else as many as fit, on the bin width `args.bin`;
    and its summary's figures. TooFew for fewer than two FFTs of its
    slowest stream, ValueError for --rows too many or a --bin that gives
    a stream no FFT."""
    # The blocks' reach, the rows that fit, each stream's FFT.
    ranges = [((s.centre - take.own_rate(s) / 2) / 1e6, (s.centre + take.own_rate(s) / 2) / 1e6)
              for s in take.streams]
    rows_max = WATERFALL_HEIGHT_MAX - top_height(lanes(ranges, take.signals)[1]) - WATERFALL_MARGINS["bottom"]
    if args.rows and args.rows > rows_max:
        raise ValueError(f"--rows {args.rows}: a picture of {WATERFALL_HEIGHT_MAX} pixels holds {rows_max} rows")
    sizes, bin_hz = fft_sizes(take, args.bin)

    # The rows of spectra, and the figures.
    drawn = downmix_rows(take, sizes, bin_hz, args.rows or rows_max)
    if drawn is None:
        raise TooFew("fewer than two FFTs of each stream in the take: too few for a picture")
    data, freqs, times, ffts = drawn
    rx, losses = take.rx, take.losses
    streams = ", ".join(f"{s.name} {take.own_rate(s) / 1e6:g} MSPS" for s in take.streams)
    figures = (f"LO {rx['lo'] / 1e6:.3f} MHz, {rx['rate'] / 1e6:g} MSPS, gain {'/'.join(map(str, rx['gain']))} dB, "
               f"bandwidth {rx['bandwidth'] / 1e6:g} MHz;   {streams};   bin {bin_hz:g} Hz, {ffts} FFTs a stream "
               f"in {len(data)} rows, {ffts / bin_hz:.3f} s")
    summary = (f"{len(data)} rows, {ffts} FFTs a stream, {ffts / bin_hz:.3f} s; the take: {losses['frames_lost']} "
               f"frames lost, drawn as zeros, {losses['socket_dropped']} datagrams dropped at the socket, "
               f"ended: {losses['ended']}")
    return Waterfall(data, freqs, times, "Downmixers: one block per stream", figures, ranges,
                     [f"{s.name}: {s.text}" for s in take.streams], "|x|² = 1"), summary


# Each kind of take: its name, its Waterfall's maker, and the options
# that it alone takes.
WATERFALL_KINDS = {SpectraTake: ("spectra", spectra_waterfall, ("scans",)),
                   DownmixTake: ("the downmixers", downmix_waterfall, ("rows", "bin"))}


def draw(args):
    """The take of `args.prefix` checked, read and drawn into
    `args.output`: the exit status (WATERFALL_EXIT_*)."""
    # The file, its format and the fonts before the take is read.
    if args.output.suffix.lower() not in WATERFALL_SUFFIXES:
        return error(f"{args.output}: a picture's file ends with {' or '.join(WATERFALL_SUFFIXES)}")
    if not str(args.output).isprintable():
        return error(f"{str(args.output)!r}: a picture's name is one line of printable characters, "
                     "as the result line names it")
    if args.output.exists():
        return error(f"{args.output}: exists")
    try:
        font = fonts()
    except OSError as e:
        return error(e)

    # The take checked, its options its kind's, then read as it fits.
    try:
        take = take_of(args.prefix)
        kind, made, options = WATERFALL_KINDS[type(take)]
        for others in WATERFALL_KINDS.values():
            for name in others[2]:
                if getattr(args, name) is not None and name not in options:
                    return error(f"--{name}: no option of a take of {kind}")
        waterfall, summary = made(take, args)
    except (OSError, Refused, ValueError) as e:
        return error(e)
    except TooFew as e:
        Style(silent=args.silent).say("No picture", e)
        return WATERFALL_EXIT_FEW

    # The picture, into a new file: its name the result.
    picture = render(waterfall, take.signals, font, args.db)
    try:
        save(picture, args.output)
    except FileExistsError:
        return error(f"{args.output}: made by another while the take was read; left as it is")
    except OSError as e:
        return error(f"{args.output}: {e}")
    print(args.output)

    # The summary: the picture, what was missed here and in the take.
    Style(silent=args.silent).say("Picture", f"{args.output}: {picture.size[0]} x {picture.size[1]} pixels, {summary}")
    return WATERFALL_EXIT_PICTURE


if __name__ == "__main__":
    sys.exit(main())
