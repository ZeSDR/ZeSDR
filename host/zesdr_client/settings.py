#
# settings.py: the settings files of zesdr and zesdr-play, zesdr's tables read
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
# One grammar of settings files for the tools on a computer (ARCH-121):
# zesdr-play's, which its C++ reader holds, read here for the Python tools
# by the same rules and in the same words. Each file given with -c is read
# as TOML (tomllib) with the line of every table and key, so that a
# refusal names its file and line; several files are merged in order, a
# later file's key replacing the earlier value, an array replaced whole,
# and a [band.<name>] or a [downmix.<name>] replaced whole. A tool reads the
# tables it takes and leaves another tool's alone; a table that no tool
# has is refused. A file is named by its path, or a shipped take by its
# name alone: located() makes a name without a / that names no file the
# shipped directory's file of that name, as zesdr-play's -c does.
#
#     settings = read(["site.toml", "spectrumengine-gnss.toml"],
#                     takes=("server", "radio", "band"))
#     settings.radio.rate, settings.server.device
#     settings.bands.blocks("gnss")
#
# The tables read here, each in zesdr-play's types and ranges, are
# zesdr's: [server] (device, key, token, fingerprint) and [radio] (mode,
# rate, rx and tx with lo, bandwidth, gain and channel); the bands are
# bands.py's. [spectrum] and [waterfall] are zesdr-play's alone, left
# alone here.

import math
import os
import re
from dataclasses import dataclass, field

from . import bands as bands_module
from .tomlfiles import kind, merge, read_file, shipped_directory, shown
from .transport import check_address, check_fingerprint
from .words import IQ_SET_CHANNELS_MAX, RADIO_MODES, REQUEST_FIELD_MAX
from .zesdr_constants import ZESDR_GAIN_DB_MAX, ZESDR_WHOLE_HZ_MAX

# Every tool's tables (ARCH-121): another tool's is left alone, one that
# none has is refused.
SETTINGS_TABLES = ("server", "radio", "spectrum", "downmix", "take", "record", "play", "band", "waterfall")
# A ${NAME} of a string, and its name's characters.
SETTINGS_VARIABLE = re.compile(r"[A-Za-z_][A-Za-z0-9_]*")
# The values of a table, as zesdr-play's reader takes them -------------------

def numeric(merged, path, key, takes):
    """The number at `path` (an integer or a float, no boolean)."""
    value = value_at(merged.data, path)
    if isinstance(value, bool) or not isinstance(value, (int, float)):
        raise merged.refused(path, f"{key} takes {takes}, not {kind(value)}")
    return value


def hz(merged, path, key, low, high=ZESDR_WHOLE_HZ_MAX):
    """A frequency or a rate in whole Hz from `low` to `high`."""
    takes = f"whole Hz from {shown(low)}" + (f" to {shown(high)}" if high < ZESDR_WHOLE_HZ_MAX else "")
    v = numeric(merged, path, key, takes)
    if not math.isfinite(v) or not low <= v <= high or v != math.floor(v):
        raise merged.refused(path, f"{key} takes {takes}, not {shown(v)}")
    return int(v)


def whole(merged, path, key, low, high):
    """An integer from `low` to `high`: a float, even 16.0, refused."""
    takes = f"a whole number from {low} to {high}"
    value = value_at(merged.data, path)
    if isinstance(value, bool) or not isinstance(value, int):
        raise merged.refused(path, f"{key} takes {takes}, not {kind(value)}")
    if not low <= value <= high:
        raise merged.refused(path, f"{key} takes {takes}, not {value}")
    return value


def text(merged, path, key):
    """A string, its ${NAME} and $$ expanded from the environment."""
    value = value_at(merged.data, path)
    if not isinstance(value, str):
        raise merged.refused(path, f"{key} takes a string, not {kind(value)}")
    try:
        return expand(value)
    except ValueError as e:
        raise merged.refused(path, f"{key}: {e}") from None


def word(merged, path, key, words):
    """One of `words`."""
    value = value_at(merged.data, path)
    listed = ", ".join(f'"{w}"' for w in words)
    if not isinstance(value, str):
        raise merged.refused(path, f"{key} takes one of {listed}, not {kind(value)}")
    if value not in words:
        raise merged.refused(path, f'{key} takes one of {listed}, not "{value}"')
    return value


def table(merged, path, key, example):
    """The table at `path`, refused otherwise with an example."""
    value = value_at(merged.data, path)
    if not isinstance(value, dict):
        raise merged.refused(path, f"{key} takes a table, {example}, not {kind(value)}")
    return value


def value_at(data, path):
    """The value at `path` of the tables `data`."""
    for key in path:
        data = data[key]
    return data


def expand(value):
    """`value` with each ${NAME} the environment's NAME, which must be
    set, and each $$ one $; ValueError for any other $."""
    out, i = [], 0
    while i < len(value):
        # Every character but a $ as it is; $$ one $.
        if value[i] != "$":
            out.append(value[i])
            i += 1
            continue
        if value[i + 1:i + 2] == "$":
            out.append("$")
            i += 2
            continue

        # ${NAME}, set in the environment.
        name = SETTINGS_VARIABLE.match(value, i + 2) if value[i + 1:i + 2] == "{" else None
        if not name or value[name.end():name.end() + 1] != "}":
            raise ValueError(f"a $ takes ${{NAME}} or $$, not {value[i:]}")
        if name[0] not in os.environ:
            raise ValueError(f"the environment's {name[0]} is not set")
        out.append(os.environ[name[0]])
        i = name.end() + 1
    return "".join(out)


# The tables ----------------------------------------------------------------

@dataclass
class Server:
    """[server]: the board, and how to log in; None where not given."""
    device: str = None
    key: str = None
    token: str = None
    fingerprint: str = None


@dataclass
class Direction:
    """[radio] rx or tx: its channel in 1R1T, its LO and bandwidth in Hz
    (0: not given), its gain in dB, one value or one per channel."""
    channel: int = 1
    lo: int = 0
    bandwidth: int = 0
    gain: tuple = ()


@dataclass
class RadioSettings:
    """[radio]: the mode (None: not given, the tool's own), the receive
    rate in Hz (0: not given), and the two directions."""
    given: bool = False
    mode: str = None
    rate: int = 0
    rx: Direction = field(default_factory=Direction)
    tx: Direction = field(default_factory=Direction)


@dataclass
class Settings:
    """The settings files' tables that a tool takes, the bands of every
    layer (bands.Bands), and `merged`, the files merged (tomlfiles.Merged),
    whose refused() names a value's file and line."""
    server: Server = field(default_factory=Server)
    radio: RadioSettings = field(default_factory=RadioSettings)
    bands: object = None
    merged: object = None


def keys(merged, path, names):
    """The keys of the table at `path`, each refused unless in `names`."""
    found = value_at(merged.data, path)
    for name in found:
        if name not in names:
            raise merged.refused(path + (name,), f"[{'.'.join(path)}] has no key {name}")
    return found


def read_server(merged):
    """[server]: its keys, each a string; device an address of the
    server, fingerprint the certificate's SHA-256 in hex, each refused at
    its line otherwise (ARCH-101)."""
    server = Server()
    for name in keys(merged, ("server",), ("device", "key", "token", "fingerprint")):
        value = text(merged, ("server", name), f"[server] {name}")
        try:
            if name == "fingerprint":
                check_fingerprint(value)
            elif name == "device":
                check_address(value)
        except ValueError as e:
            # check_fingerprint() says what the key takes, check_address()
            # what is wrong with the value.
            reason = f"[server] fingerprint {e}" if name == "fingerprint" else f"[server] device: {e}"
            raise merged.refused(("server", name), reason) from None
        setattr(server, name, value)
    return server


def read_gain(merged, path, key):
    """A gain in dB: one number for every channel, or an array of them,
    one per channel of the mode."""
    value = value_at(merged.data, path)
    each = [path + (k,) for k in range(len(value))] if isinstance(value, list) else [path]
    if isinstance(value, list) and not value:
        raise merged.refused(path, f"{key} takes a number, or one per channel")
    gains = []
    for one in each:
        db = numeric(merged, one, key, "a number")
        if not math.isfinite(db):
            raise merged.refused(one, f"{key} takes a number, not {shown(db)}")
        if abs(db) > ZESDR_GAIN_DB_MAX:
            raise merged.refused(one, f"{key} takes a gain within {ZESDR_GAIN_DB_MAX} dB of 0")
        gains.append(db)
    return tuple(gains)


def read_direction(merged, name):
    """[radio] rx or tx, a table of the direction's settings."""
    path, key = ("radio", name), f"[radio] {name}"
    table(merged, path, key, "{ lo = 2.42e9, bandwidth = 10e6, gain = 20 }")
    direction = Direction()
    for setting in value_at(merged.data, path):
        here, sub = path + (setting,), f"{key} {setting}"
        if setting == "channel":
            direction.channel = whole(merged, here, sub, 1, IQ_SET_CHANNELS_MAX)
        elif setting == "lo":
            direction.lo = hz(merged, here, sub, 1)
        elif setting == "bandwidth":
            direction.bandwidth = hz(merged, here, sub, 1, REQUEST_FIELD_MAX)
        elif setting == "gain":
            direction.gain = read_gain(merged, here, sub)
        else:
            raise merged.refused(here, f"{key} has no key {setting}")
    return direction


def read_radio(merged):
    """[radio]: the mode, the rate and the two directions; a direction's
    channel and gains checked against the mode."""
    radio = RadioSettings(given=True)
    for name in keys(merged, ("radio",), ("mode", "rate", "rx", "tx")):
        if name == "mode":
            radio.mode = word(merged, ("radio", name), "[radio] mode", tuple(RADIO_MODES))
        elif name == "rate":
            radio.rate = hz(merged, ("radio", name), "[radio] rate", 1, REQUEST_FIELD_MAX)
        else:
            setattr(radio, name, read_direction(merged, name))

    # Each direction's channel and gains, against the mode (2r2t where it
    # is not given, as in zesdr-play).
    mode = radio.mode or "2r2t"
    channels = 2 if mode == "2r2t" else 1
    for name in ("rx", "tx"):
        direction = getattr(radio, name)
        if mode == "2r2t" and "channel" in merged.data["radio"].get(name, {}):
            raise merged.refused(("radio", name, "channel"),
                                 f"[radio] {name} channel is for 1r1t alone: 2r2t has both")
        if len(direction.gain) > 1 and len(direction.gain) != channels:
            raise merged.refused(("radio", name, "gain"), f"[radio] {name} gain takes a number, or {channels} "
                                                          f"in {mode}, one per channel")
    return radio


READERS = {"server": read_server, "radio": read_radio}


def located(name):
    """The settings file `name` names: `name` itself, or, for a name
    without a / that names nothing here, the shipped directory's file of
    that name where there is one (ARCH-121). An empty name, and one that
    names a directory here, are taken as given, which reading refuses."""
    # A path, or a file of that name here, as it is named.
    if not name or "/" in name or os.path.exists(name):
        return name

    # A shipped take of that name; else the name, which reading refuses.
    shipped = shipped_directory() / name
    return str(shipped) if shipped.exists() else name


def read(paths, takes):
    """The settings of the files `paths`, merged in order, of the tables
    `takes`: READERS' names, and "band" for the bands of every layer
    (bands.load(); None without it, so that a tool that names no band
    needs no bands file). Refused naming the file and line of what is
    refused: a table no tool has, a value of another type or range."""
    # The files merged, and every table checked to be some tool's.
    files = [read_file(path) for path in paths]
    merged = merge(files)
    for name in sorted(merged.data):
        if not isinstance(merged.data[name], dict):
            raise merged.refused((name,), f"a key outside a table: {name}")
        if name not in SETTINGS_TABLES:
            raise merged.refused((name,), f"no table [{name}]")

    # The tables this tool takes, then the bands of every layer.
    settings = Settings(merged=merged)
    for name in takes:
        if name in merged.data and name in READERS:
            setattr(settings, name, READERS[name](merged))
    if "band" in takes:
        settings.bands = bands_module.load(settings=files)
    return settings


def set_up_radio(radio, settings):
    """The radio (zesdr_client.radio.Radio, its lease held) set up from
    [radio] (`settings`, a RadioSettings) as zesdr-play sets it
    up: init in the mode (2r2t where none is given) with its channels,
    tune, then receive's rate, LO, bandwidth and gain, then transmit's,
    each only where given; a gain on every channel, or one per channel
    of the mode. Returns what was set up, as a line says it."""
    # The chip anew in its mode, tuned.
    mode = settings.mode or "2r2t"
    one = mode == "1r1t"
    radio.init(mode, rx=settings.rx.channel, tx=settings.tx.channel)

    # Receive's settings, the rate first, then transmit's.
    for name, path in (("rx", radio.rx), ("tx", radio.tx)):
        direction = getattr(settings, name)
        for setting, hz in (("rate", settings.rate if name == "rx" else 0), ("lo", direction.lo),
                            ("bandwidth", direction.bandwidth)):
            if hz:
                setattr(path, setting, hz)
        channels = [direction.channel] if one else [1, 2]
        if len(direction.gain) == 1:
            path.set_gain(direction.gain[0])
        for channel, db in zip(channels, direction.gain if len(direction.gain) > 1 else ()):
            path.set_gain(db, channel)
    return f"{mode}, RX{settings.rx.channel} and TX{settings.tx.channel}" if one else mode
