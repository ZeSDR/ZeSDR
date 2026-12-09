#
# tomlfiles.py: TOML files read with their lines, and merged in order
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
# The TOML files of the tools on a computer, the settings files and the
# bands' files (ARCH-120, ARCH-121): each read with tomllib, the line of
# every table and key found beside it, so that a refusal names its file
# and line as zesdr-play's toml++ does; several merged in order, a later
# file's key replacing the earlier value, an array replaced whole, and a
# member of [band] or [downmix] replaced whole. tomllib gives no lines but
# a syntax error's, so lines_of() reads them from the text: headers and
# keys at a line's start, as the project's files write them. The shipped
# directory, <sys.prefix>/share/zesdr, holds the shipped files: the bands
# and the shipped takes (ARCH-120, ARCH-121).

import copy
import math
import re
import sys
import tomllib
from dataclasses import dataclass, field
from pathlib import Path

from .zesdr_constants import ZESDR_SHARE_DIRECTORY, ZESDR_WHOLE_HZ_MAX

# The tables whose members a later file replaces whole, not key by key.
TOML_WHOLE = ("band", "downmix")
# One part of a dotted key: a basic string, a literal string or a bare key.
TOML_PART = re.compile(r"""\s*(?:"((?:[^"\\]|\\.)*)"|'([^']*)'|([A-Za-z0-9_\-]+))\s*""")
TOML_STRINGS = ('"""', "'''")         # A multi-line string's delimiters.


class Refused(ValueError):
    """A value or a file refused: its `file`, its `line` (0: none) and
    `reason`, written "FILE:LINE: reason" as zesdr-play writes it."""

    def __init__(self, file, line, reason):
        """Takes where and why."""
        self.file, self.line, self.reason = str(file), line, reason
        super().__init__(f"{self.file}:{line}: {reason}" if line else f"{self.file}: {reason}")


# The files and their merge --------------------------------------------------

def lines_of(text):
    """The line of each table and key of the TOML `text`: {path: line},
    a path a tuple of keys, an array of tables' member by its index
    ((waterfall, signals, 0)), every prefix of a path at the line that
    first implies it (band.x.start = 1 gives (band,) and (band, x)). A
    key inside an inline table is found by the key that holds it; a line
    inside a multi-line array or string is no header and no key."""
    found, table, members, depth, open_string = {}, (), {}, 0, None
    for number, line in enumerate(text.splitlines(), 1):
        # Inside a value that goes on: only its end is looked for.
        if depth or open_string:
            depth, open_string = scan(line, depth, open_string)
            continue

        # A header opens a table, or the next member of an array of them.
        stripped = line.lstrip()
        double = stripped.startswith("[[")
        keys, rest = dotted_key(stripped[2 if double else 1:]) if stripped.startswith("[") else (None, "")
        if keys and rest.lstrip().startswith("]]" if double else "]"):
            table = keys
            if double:
                members[table] = members.get(table, -1) + 1
                table += (members[table],)
            record(found, table, number)
            continue

        # A key of the table open, and its value, which may go on.
        keys, rest = dotted_key(stripped)
        if keys and rest.startswith("="):
            record(found, table + keys, number)
            depth, open_string = scan(rest[1:], 0, None)
    return found


def record(found, path, number):
    """`number` as the line of `path` and of each of its prefixes that
    has none yet."""
    for end in range(1, len(path) + 1):
        found.setdefault(path[:end], number)


def dotted_key(text):
    """The dotted key at the start of `text`: (its keys as a tuple, the
    text after it), or (None, text) where none begins there."""
    keys, at = [], 0
    while True:
        part = TOML_PART.match(text, at)
        if not part or part.end() == at:
            return None, text
        keys.append(next(g for g in part.groups() if g is not None))
        at = part.end()
        if not text.startswith(".", at):
            return tuple(keys), text[at:]
        at += 1


def scan(text, depth, open_string):
    """A value's text read on from the state (`depth`, the brackets and
    braces open; `open_string`, the delimiter of a multi-line string
    open, or None): the state at its end. Strings and comments hold no
    bracket."""
    i = 0
    while i < len(text):
        # Inside a multi-line string: its end.
        if open_string:
            end = text.find(open_string, i)
            if end < 0:
                return depth, open_string
            i, open_string = end + 3, None
            continue

        # A string of any kind, a comment, a bracket.
        delimiter = next((d for d in TOML_STRINGS if text.startswith(d, i)), None)
        if delimiter:
            i, open_string = i + 3, delimiter
        elif text[i] == '"':
            i += 1
            while i < len(text) and text[i] != '"':
                i += 2 if text[i] == "\\" else 1
            i += 1
        elif text[i] == "'":
            end = text.find("'", i + 1)
            i = end + 1 if end >= 0 else len(text)
        elif text[i] == "#":
            break
        else:
            depth += (text[i] in "[{") - (text[i] in "]}")
            i += 1
    return depth, open_string


@dataclass
class Merged:
    """Settings files merged: `data`, the tables as tomllib gives them,
    and `origin`, {path: (file, line)} of what each file gave."""
    data: dict = field(default_factory=dict)
    origin: dict = field(default_factory=dict)

    def where(self, path):
        """(file, line) of the value at `path`, or of the nearest table
        that holds it; where none has a line, the first file without
        one."""
        for end in range(len(path), 0, -1):
            if path[:end] in self.origin:
                return self.origin[path[:end]]
        return next(iter(self.origin.values()), ("", 0))[0], 0

    def refused(self, path, reason):
        """A Refused of the value at `path`."""
        return Refused(*self.where(path), reason)


def shipped_directory():
    """The shipped directory, the environment's: <sys.prefix>/share/zesdr,
    as zesdr-play finds it beside its bin."""
    return Path(sys.prefix) / ZESDR_SHARE_DIRECTORY


def read_file(path):
    """The TOML file at `path` as a Merged of itself. Refused naming
    the file, and the line of a mistake of its syntax."""
    try:
        with open(path, encoding="utf-8") as f:     # An empty path is no file, as Path("") is ".".
            text = f.read()
    except (OSError, UnicodeDecodeError) as e:
        raise Refused(path, 0, str(getattr(e, "strerror", None) or e)) from None
    try:
        data = tomllib.loads(text)
    except tomllib.TOMLDecodeError as e:
        raise Refused(path, getattr(e, "lineno", 0), getattr(e, "msg", str(e))) from None
    return Merged(data, {key: (str(path), line) for key, line in lines_of(text).items()})


def merge(files):
    """The Merged of `files` (Merged each, read_file's), later over
    earlier: a key replaces the earlier value, an array is replaced
    whole, a member of TOML_WHOLE's tables is replaced whole."""
    merged = Merged()
    for one in files:
        into(merged, one, merged.data, one.data, ())
    return merged


def into(merged, one, old, new, path):
    """Merges the table `new` of the file `one`, at `path`, into the
    table `old` of `merged`."""
    for key, value in new.items():
        here = path + (key,)
        whole = len(path) == 1 and path[0] in TOML_WHOLE
        if isinstance(value, dict) and isinstance(old.get(key), dict) and not whole:
            # A table both have: key by key; its own line the earlier
            # file's, as zesdr-play's merge keeps it.
            if here not in merged.origin and here in one.origin:
                merged.origin[here] = one.origin[here]
            into(merged, one, old[key], value, here)
            continue

        # A value, an array or a whole member: the later file's, with its
        # lines.
        old[key] = copy.deepcopy(value)
        merged.origin = {p: w for p, w in merged.origin.items() if p[:len(here)] != here}
        merged.origin.update({p: w for p, w in one.origin.items() if p[:len(here)] == here})


# A value as a refusal names it --------------------------------------------

def kind(value):
    """`value`'s TOML kind as a refusal names it."""
    kinds = ((bool, "a boolean"), (int, "an integer"), (float, "a float"), (str, "a string"),
             (dict, "a table"), (list, "an array"))
    return next((name for t, name in kinds if isinstance(value, t)), "a date or a time")


def shown(value):
    """A number as a refusal writes it: a whole one in full."""
    if math.isfinite(value) and value == math.floor(value) and abs(value) <= ZESDR_WHOLE_HZ_MAX:
        return str(int(value))
    return f"{value:g}"
