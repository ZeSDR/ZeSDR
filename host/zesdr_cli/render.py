#
# render.py: the command line's output: JSON lines, the pretty form, progress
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
# What the command line writes (REQ-RAD-001, REQ-HOST-005). A reply is
# one JSON line on standard output: res, cmd, then the reply's fields by their
# names. On a terminal, unless --json, it is shown pretty instead, in the
# tools' one style (zesdr_client.report): a label in a column, the value
# bold, its unit dim, and a failure on standard error, its label red.
# Progress and every other message for a person go to standard error, as
# the style writes them; with --silent nothing is written there but a
# failure, and the replies stay on standard output. --plain and --color
# are the style's. An error of the command line itself (its own options)
# goes to standard error, red, also with --silent.

import json
import sys

from zesdr_client._pb import zesdr_pb2 as pb
from zesdr_client.report import (REPORT_CYAN, REPORT_DIM, REPORT_ERROR, REPORT_GREEN, REPORT_LABEL_WIDTH,
                                 REPORT_RED, Style)

RENDER_SCALES = ((10**9, "G"), (10**6, "M"), (10**3, "k"))
RENDER_MILLI = 1000                            # Thousandths of a unit in the unit.
# A field's unit by the suffix of its name (the .proto's units).
RENDER_UNITS = {"hz": "Hz", "mdb": "dB", "mc": "°C", "mv": "V", "ms": "ms", "us": "µs", "fs": "fs", "kb": "kB"}
# The units whose fields hold thousandths of them: a gain, a temperature, a
# voltage.
RENDER_THOUSANDTHS = ("dB", "°C", "V")
# A unit's ASCII form, written without colour.
RENDER_ASCII = {"µs": "us", "°C": "C"}
RENDER_HEX_DIGITS = pb.hex_digits              # The option a field's hex form is read from.


def fields_of(message):
    """The fields of the Protobuf `message` as the JSON line writes them,
    in their order: every field without presence, one with presence when
    it is set, a repeated one always ([] when empty); a 64-bit number a
    number, a field with hex_digits a hex string ("0x037"), bytes lower-
    case hex, an enumeration its name, a message a dict."""
    out = {}
    for field in message.DESCRIPTOR.fields:
        value = getattr(message, field.name)
        if field.is_repeated:
            out[field.name] = [value_of(field, v) for v in value]
        elif not field.has_presence or message.HasField(field.name):
            out[field.name] = value_of(field, value)
    return out


def value_of(field, value):
    """One value of `field` as the JSON line writes it."""
    if field.message_type is not None:
        return fields_of(value)
    if field.enum_type is not None:
        known = field.enum_type.values_by_number.get(value)
        return known.name if known else value
    if field.type == field.TYPE_BYTES:
        return value.hex()
    digits = field.GetOptions().Extensions[RENDER_HEX_DIGITS]
    return f"0x{value:0{digits}x}" if digits else value


def json_line(record):
    """`record` as one JSON line, without spaces."""
    return json.dumps(record, separators=(",", ":"), ensure_ascii=False) + "\n"


class Output(Style):
    """Where and how the command line writes: `json_lines` (--json), and
    the style's `plain` (--plain), `colour` (--color's WHEN) and `silent`
    (--silent)."""

    def __init__(self, json_lines=False, plain=False, colour="auto", silent=False):
        """Takes the options; the streams are the process's."""
        super().__init__(plain, colour, silent)
        self.pretty = not json_lines and sys.stdout.isatty()

    def reply(self, cmd, fields):
        """A command's success: its reply's `fields` (fields_of())."""
        if not self.pretty:
            self.write(sys.stdout, json_line({"res": 0, "cmd": cmd, **fields}))
            return
        lines = self.pretty_lines(fields, "") or [self.paint(sys.stdout, "OK", REPORT_GREEN)]
        self.write(sys.stdout, "".join(f"{line}\n" for line in lines))

    def failure(self, cmd, res, reason, line=None):
        """A command's failure: its `res` (a negative errno), the `reason`
        and, in a script, its `line`: the JSON line on standard output,
        or on a terminal its pretty form on standard error."""
        record = {"res": res, "cmd": cmd, "error": reason, **({"line": line} if line else {})}
        if not self.pretty:
            self.write(sys.stdout, json_line(record))
            return
        where = f"line {line}: " if line else ""
        self.write(sys.stderr, f"{self.label(sys.stderr, REPORT_ERROR, REPORT_RED)}{where}{cmd}: {reason} "
                               f"{self.paint(sys.stderr, f'({res})', REPORT_DIM)}\n")

    def log(self, name, fields):
        """A line a long request reports as it goes (Progress.detail),
        in front of its reply: `"log": name` and its fields."""
        if not self.pretty:
            self.write(sys.stdout, json_line({"log": name, **fields}))
            return
        values = "  ".join(line.strip() for line in self.pretty_lines(fields, ""))
        self.write(sys.stdout, f"{self.label(sys.stdout, name, REPORT_CYAN)}{values}\n")

    def pretty_lines(self, fields, indent):
        """The lines of `fields` on a terminal: each field's name, without
        its unit, in the labels' column, then its value; a message's fields
        indented below it, a list of them numbered."""
        lines = []
        width = max([REPORT_LABEL_WIDTH - len(indent)] + [len(n) + 1 for n in fields])
        for name, value in fields.items():
            label, unit = label_unit(name)
            head = indent + self.paint(sys.stdout, label, REPORT_CYAN) + " " * (width - len(label))
            if isinstance(value, dict):
                lines += [indent + self.paint(sys.stdout, label, REPORT_CYAN)] + self.pretty_lines(value, indent + "  ")
            elif value and isinstance(value[0] if isinstance(value, list) else None, dict):
                for i, item in enumerate(value, 1):
                    lines += [indent + self.paint(sys.stdout, f"{label} {i}", REPORT_CYAN)]
                    lines += self.pretty_lines(item, indent + "  ")
            else:
                lines.append(head + self.pretty_value(value, unit))
        return lines

    def pretty_value(self, value, unit):
        """A value, or a list of them, with its unit: a frequency scaled
        to k, M or G; a gain in dB, a temperature in °C and a voltage in V
        from their thousandths (a whole unit as an integer, a part with
        its decimals); a truth as yes or no, an empty list none."""
        values = value if isinstance(value, list) else [value]
        if not values:
            return self.paint(sys.stdout, "none", REPORT_DIM)
        if unit == "Hz" and all(isinstance(v, int) for v in values):
            scale, prefix = next(((s, p) for s, p in RENDER_SCALES if min(abs(v) for v in values) >= s), (1, ""))
            values, unit = [f"{v / scale:.6f}".rstrip("0").rstrip(".") for v in values], prefix + unit
        elif unit in RENDER_THOUSANDTHS and all(isinstance(v, int) for v in values):
            values = [f"{v / RENDER_MILLI:.3f}".rstrip("0").rstrip(".") for v in values]
        if not self.colour[sys.stdout]:
            unit = RENDER_ASCII.get(unit, unit)  # ASCII alone without colour.
        text = ", ".join(("yes" if v else "no") if isinstance(v, bool) else str(v) for v in values)
        return self.figure(sys.stdout, text, unit)


def label_unit(name):
    """A field's label and unit from its name: `offset_us` is "Offset"
    in µs; `last_sync` is "Last sync", without a unit."""
    stem, _, suffix = name.rpartition("_")
    label, unit = (stem, RENDER_UNITS[suffix]) if stem and suffix in RENDER_UNITS else (name, "")
    return label[:1].upper() + label[1:].replace("_", " "), unit
