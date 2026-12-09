#
# bands.py: the bands the tools on a computer know by name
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
# The named bands (REQ-HOST-007, ARCH-120), in TOML, a table [band.<name>]
# each: its text, and a range (start and stop in whole Hz), scanned as one
# block, or bands, the names of other bands, whose blocks it is. They come
# in three layers, a later band replacing an earlier one of its name: the
# shipped file (<sys.prefix>/share/zesdr/bands.toml), the user's
# (~/.config/zesdr/bands.toml) and the settings files' [band] tables.
#
#     bands = load()                      the shipped and the user's
#     bands.blocks("wifi")    [Block("ism-2g4", ...), Block("ism-5g8", ...)]
#
# Every band is checked when the layers are read, not only the one asked
# for, and a refusal names the band's file and its table's line, in the
# words zesdr-play's reader uses (server/radio/bands.cc): a key a band
# does not have, a range and bands together or neither, a frequency that
# is no whole Hz above 0, a start not below its stop, a name that no band
# has, a cycle, two blocks of one band that overlap. What only a scan's
# rate decides (the bands it takes, the LO's range) is the band plan's.

import os
import pwd
import re
from dataclasses import dataclass
from pathlib import Path

from .tomlfiles import Merged, Refused, kind, merge, read_file, shipped_directory, shown
from .zesdr_constants import (ZESDR_BAND_DEPTH_MAX, ZESDR_BAND_NAME_PATTERN, ZESDR_BANDS_FILE, ZESDR_CONFIG_DIRECTORY,
                              ZESDR_WHOLE_HZ_MAX)

BANDS_NAME = re.compile(ZESDR_BAND_NAME_PATTERN)
BANDS_KEYS = ("bands", "start", "stop", "text")


@dataclass(frozen=True)
class Block:
    """A range scanned as one: its band's `name`, `start` and `stop` in
    Hz."""
    name: str
    start: int
    stop: int


class Bands:
    """The bands of the layers merged (a Merged whose `band` table holds
    them), every one checked."""

    def __init__(self, merged):
        """Takes the merged layers and checks every band; Refused for
        the first band refused, the bands in name order."""
        # Each band on its own, then the names its members give, then each
        # band's blocks, walked once and kept, for a cycle and an overlap.
        self.merged, self.walked = merged, {}
        self.table = merged.data.get("band", {})
        names = self.names()
        for name in names:
            self.check(name)
        for name in names:
            self.members_known(name)
        for name in names:
            self.overlaps(name, self.walk(name, (name,)))

    def names(self):
        """The bands' names, in order."""
        return sorted(self.table)

    def refused(self, name, reason):
        """A Refused at the band `name`'s table."""
        return self.merged.refused(("band", name), reason)

    def check(self, name):
        """The band `name` on its own: its name, its keys and values."""
        # Its name and its keys.
        band = self.table[name]
        if not BANDS_NAME.fullmatch(name):
            raise self.refused(name, f"[band.{name}]: a band's name is lower-case words or digits joined by -")
        if not isinstance(band, dict):
            raise self.refused(name, f"[band.{name}] is no table")
        for key in sorted(band):
            if key not in BANDS_KEYS:
                raise self.refused(name, f"[band.{name}] has no key {key}")

        # Its text, then a range or bands, one of them.
        if not isinstance(band.get("text"), str) or not band["text"]:
            raise self.refused(name, f"[band.{name}] needs its text")
        ranged = "start" in band or "stop" in band
        if ranged == ("bands" in band):
            raise self.refused(name, f"[band.{name}] takes a range, start and stop, or bands, one of them")
        if ranged:
            self.check_range(name, band)
        elif not isinstance(band["bands"], list) or not band["bands"] \
                or not all(isinstance(m, str) for m in band["bands"]):
            raise self.refused(name, f"[band.{name}] bands takes an array of band names")

    def check_range(self, name, band):
        """The band `name`'s start and stop: both, whole Hz above 0, the
        start below the stop."""
        for key in ("start", "stop"):
            value = band.get(key)
            if value is None:
                raise self.refused(name, f"[band.{name}] takes start and stop together")
            if isinstance(value, bool) or not isinstance(value, (int, float)):
                raise self.refused(name, f"[band.{name}] {key} takes whole Hz above 0, not {kind(value)}")
            if not 0 < value <= ZESDR_WHOLE_HZ_MAX or value != int(value):
                raise self.refused(name, f"[band.{name}] {key} takes whole Hz above 0, not {shown(value)}")
        if band["start"] >= band["stop"]:
            raise self.refused(name, f"[band.{name}]: {shown(band['start'])} to {shown(band['stop'])} Hz is no "
                                     f"range: its start must lie below its stop")

    def members_known(self, name):
        """Every member of the band `name` is a band."""
        for member in self.table[name].get("bands", ()):
            if member not in self.table:
                raise self.refused(name, f"[band.{name}]: no band {member}")

    def walk(self, name, path):
        """The blocks of the band `name`, reached by `path` (the names
        from the first band asked, `name` last), each once, kept for the
        next walk that reaches it; Refused at the band that names a band
        of its path (a cycle), or one deeper than ZESDR_BAND_DEPTH_MAX."""
        # A band walked before; one with a range, one block.
        if name in self.walked:
            return self.walked[name]
        band = self.table[name]
        if "bands" not in band:
            return [Block(name, int(band["start"]), int(band["stop"]))]
        if len(path) > ZESDR_BAND_DEPTH_MAX:
            raise self.refused(name, f"[band.{name}]: bands named more than {ZESDR_BAND_DEPTH_MAX} deep")

        # Its members' blocks, in order, each once.
        blocks = []
        for member in band["bands"]:
            if member in path:
                raise self.refused(name, f"[band.{name}]: a cycle: {' -> '.join(path + (member,))}")
            blocks += [b for b in self.walk(member, path + (member,)) if b not in blocks]
        self.walked[name] = blocks
        return blocks

    def overlaps(self, name, blocks):
        """Refused when two of the band `name`'s blocks overlap."""
        ordered = sorted(blocks, key=lambda b: (b.start, b.stop))
        for low, high in zip(ordered, ordered[1:]):
            if high.start < low.stop:
                raise self.refused(name, f"[band.{name}]: {low.name} and {high.name} overlap")

    def has(self, name):
        """Whether a band is named `name`."""
        return name in self.table

    def blocks(self, name):
        """The band `name`'s blocks, in order; ValueError naming the
        bands for a name that is none."""
        if name not in self.table:
            raise ValueError(f"no band {name!r}: {', '.join(self.names())}")
        return self.walk(name, (name,))

    def text(self, name):
        """What the band `name` is."""
        return self.table[name]["text"]

    def file(self, name):
        """The file that gave the band `name`."""
        return self.merged.where(("band", name))[0]

    def listing(self):
        """Every band, by name: its text, its file and its blocks, as the
        tools list them (--list-presets)."""
        return {name: {"text": self.text(name), "file": self.file(name),
                       "blocks": [{"name": b.name, "start": b.start, "stop": b.stop} for b in self.blocks(name)]}
                for name in self.names()}


def shipped_file():
    """The shipped layer's file: bands.toml in the shipped directory, the
    environment's (ARCH-120)."""
    return shipped_directory() / ZESDR_BANDS_FILE


def user_file():
    """The user's layer's file, beside the file of pins:
    ~/.config/zesdr/bands.toml, the home directory HOME's, else the
    account's, as zesdr-play finds it."""
    home = os.environ.get("HOME") or pwd.getpwuid(os.getuid()).pw_dir
    return Path(home) / ZESDR_CONFIG_DIRECTORY / ZESDR_BANDS_FILE


def load(settings=()):
    """The bands of the shipped file (shipped_file()), the user's file
    (user_file()) where it exists, and the [band] tables of `settings`
    (Merged each, read_file()'s), in that order. Refused for a file that
    cannot be read, a bands file with another table than [band], a
    [band] that is no table, or a band refused."""
    # The two bands files, holding [band] tables alone.
    user = user_file()
    try:
        files = [read_file(shipped_file())] + ([read_file(user)] if user.exists() else [])
    except PermissionError as e:
        raise Refused(user, 0, e.strerror) from None
    for one in files:
        for table, value in one.data.items():
            if not isinstance(value, dict):
                raise one.refused((table,), f"a key outside a table: {table}")
            if table != "band":
                raise one.refused((table,), f"a bands file holds [band] tables alone, not [{table}]")

    # The layers merged, the settings files' [band] last.
    merged = merge(files + list(settings))
    return Bands(Merged({"band": merged.data.get("band", {})}, merged.origin))
