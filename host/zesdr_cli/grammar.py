#
# grammar.py: the command line's grammar: commands, their forms and words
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
# The grammar's framework: a command is its forms, a form its words and the
# request it makes, declared once, in a file per domain in commands/; the
# parser, the completion in a session and in the shell, and the checks read
# that one declaration. A command's name is not written: it is the `command`
# option of the requests its forms make, read from the protocol's descriptors
# (ARCH-102), and a form whose request has none, or a command whose forms name
# two, is refused when it is declared. Only a command that makes no request at
# all (help, quit) names itself.
#
#     command(Form("rx_get", Choice("setting", SETTINGS)),
#             Form("rx_set", Choice("setting", {"lo": "SETTING_LO"}),
#                  Frequency("hz", "HZ")))
#     cmd, form, values = parse(["rx", "lo"])
#     complete(["rx"], "l")                  ["lo"]

import glob
import ipaddress
import itertools
import os
import re
from decimal import Decimal
from pathlib import Path

from zesdr_client._pb import zesdr_pb2 as pb
from zesdr_client.words import RADIO_MDB

# One number syntax for every address, offset and length:
# decimal, or hexadecimal with 0x.
GRAMMAR_NUMBER = re.compile(r"[+-]?(?:0x[0-9a-fA-F]+|[0-9]+)")
# A frequency in Hz with a fraction and a suffix k, M or G (2.4G, 30.72M).
GRAMMAR_FREQUENCY = re.compile(r"([0-9]+(?:\.[0-9]*)?|\.[0-9]+)([kMG]?)")
# The same with a sign, for a frequency that may lie below 0 (-1M).
GRAMMAR_SIGNED_FREQUENCY = re.compile(r"([+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+))([kMG]?)")
GRAMMAR_SCALE = {"": 1, "k": 10**3, "M": 10**6, "G": 10**9}
# A gain in dB with at most two decimals, as people type it; the wire
# carries thousandths (_mdb, RADIO_MDB).
GRAMMAR_GAIN = re.compile(r"[+-]?[0-9]+(?:\.[0-9]{1,2})?")
# A MAC address: six bytes in hex, apart by colons (02:00:00:00:00:01).
GRAMMAR_MAC = re.compile(r"[0-9a-fA-F]{2}(?::[0-9a-fA-F]{2}){5}")
GRAMMAR_ON_OFF = {"on": True, "off": False}    # A switch's two words, a bool field's values.
GRAMMAR_HEX = "0x"                             # A hexadecimal number's prefix.
GRAMMAR_WRONG_COUNT = "a wrong number of words"   # No way of typing a form has as many.
GRAMMAR_REQUESTS = "request"                  # ClientMessage's oneof of the requests.

COMMANDS = {}                                  # Every command by its name and its aliases.


class Mismatch(ValueError):
    """A form that does not take a line's words: the reason, and `at`,
    the index of the word it refused (-1 when no way of typing it has
    as many words)."""

    def __init__(self, reason, at):
        """Takes the reason and the index."""
        super().__init__(reason)
        self.at = at


class GrammarError(ValueError):
    """A line the grammar does not take: `cmd`, the command's word (or
    the line's first), and the reason, the command's usage among it."""

    def __init__(self, cmd, reason):
        """Takes the command's word and the reason."""
        super().__init__(reason)
        self.cmd = cmd


class Word:
    """A word of a form. `field` is the request's field its value fills
    (None for a word that only selects the form), `usage` how the
    synopsis writes it."""

    field = None
    usage = ""

    def parse(self, text):
        """The word's value from `text`; ValueError with the reason when
        it does not take it."""
        raise NotImplementedError

    def candidates(self, prefix):
        """The completions of `prefix` this word offers."""
        return []


class Literal(Word):
    """A word typed as it is (`lo`, `fingerprint`)."""

    def __init__(self, text):
        """Takes the word."""
        self.usage = self.text = text

    def parse(self, text):
        """The word itself, or ValueError."""
        if text != self.text:
            raise ValueError(f"{text!r} is not {self.text!r}")
        return text

    def candidates(self, prefix):
        """The word, where it begins with `prefix`."""
        return [self.text] if self.text.startswith(prefix) else []


class Choice(Word):
    """One of a set of words, each with the value it puts into `field`:
    an enumeration's name (`{"lo": "SETTING_LO"}`). `choices` is the dict,
    or a callable that returns it when it is needed; `usage` the synopsis'
    name, the words apart by | by default."""

    def __init__(self, field, choices, usage=None):
        """Takes the field, the choices and the synopsis' name."""
        self.field, self._choices, self._usage = field, choices, usage

    @property
    def choices(self):
        """The words and their values."""
        return self._choices() if callable(self._choices) else self._choices

    @property
    def usage(self):
        """The synopsis' name, else the words apart by |."""
        return self._usage or "|".join(self.choices)

    def parse(self, text):
        """The value of the word `text`, or ValueError naming the
        words."""
        if text not in self.choices:
            raise ValueError(f"{text!r} is none of {self.usage}")
        return self.choices[text]

    def candidates(self, prefix):
        """The words that begin with `prefix`."""
        return [w for w in self.choices if w.startswith(prefix)]


class Number(Word):
    """An integer from `low` to `high`, both included, decimal or with
    0x; `usage` its name in capitals."""

    def __init__(self, field, usage, low, high):
        """Takes the field, the name and the range."""
        self.field, self.usage, self.low, self.high = field, usage, low, high

    def parse(self, text):
        """The number, checked at both ends of its range."""
        if not GRAMMAR_NUMBER.fullmatch(text):
            raise ValueError(f"{self.usage}: {text!r} is no number (decimal, or hexadecimal with 0x)")
        sign, digits = (-1 if text[0] == "-" else 1), text.lstrip("+-")
        value = int(digits[2:], 16) if digits.startswith(GRAMMAR_HEX) else int(digits, 10)
        return in_range(self.usage, sign * value, self.low, self.high, text)


class Frequency(Word):
    """A frequency in Hz, with a fraction and a suffix k, M or G, from
    `low` to `high` Hz (None: unbounded at that end); its value is whole
    Hz, and a fraction of a Hz is refused. With a `low` below 0 it takes a
    sign (`-1M`: a downmixer's band below the LO), else none."""

    def __init__(self, field, usage, low=None, high=None):
        """Takes the field, the name and the range."""
        self.field, self.usage, self.low, self.high = field, usage, low, high

    def parse(self, text):
        """The frequency in whole Hz, checked at both ends."""
        signed = self.low is not None and self.low < 0
        found = (GRAMMAR_SIGNED_FREQUENCY if signed else GRAMMAR_FREQUENCY).fullmatch(text)
        if not found:
            raise ValueError(f"{self.usage}: {text!r} is no frequency (Hz, with k, M or G: 2.4G, 30.72M)")
        hz = Decimal(found[1]) * GRAMMAR_SCALE[found[2]]
        if hz != hz.to_integral_value():
            raise ValueError(f"{self.usage}: {text} is not a whole number of Hz")
        return in_range(self.usage, int(hz), self.low, self.high, text)


class Gain(Word):
    """A gain in dB as people type it, from `low` to `high` dB in steps of
    `step` dB: 1, whole dB (the receive gain), or 0.25 (the transmit
    gain's quarters), at most two decimals. Its value is in thousandths of
    a dB (_mdb), as the wire carries it; a refusal states the range and
    the step in dB."""

    def __init__(self, field, usage, low, high, step=1):
        """Takes the field, the name, the range and the step in dB."""
        self.field, self.usage, self.low, self.high, self.step = field, usage, low, high, step

    def steps(self):
        """The step, as a refusal names it."""
        return "whole dB" if self.step == 1 else f"a multiple of {self.step} dB"

    def parse(self, text):
        """The gain in thousandths of a dB, on its step, checked at both
        ends in dB."""
        if not GRAMMAR_GAIN.fullmatch(text):
            raise ValueError(f"{self.usage}: {text!r} is no gain ({self.steps()})")
        db = Decimal(text)
        if db % Decimal(str(self.step)):
            raise ValueError(f"{self.usage}: {text} is not {self.steps()}")
        in_range(self.usage, db, self.low, self.high, text, " dB")
        return int(db * RADIO_MDB)


class File(Word):
    """A file's name, `~` expanded; completed from the file system. Its
    value is the Path; the form reads or writes it."""

    def __init__(self, field, usage):
        """Takes the field and the name."""
        self.field, self.usage = field, usage

    def parse(self, text):
        """The path."""
        return Path(text).expanduser()

    def candidates(self, prefix):
        """The files and directories (with a /) whose names begin with
        `prefix`."""
        names = glob.glob(glob.escape(os.path.expanduser(prefix)) + "*")
        if prefix.startswith("~"):
            home = os.path.expanduser("~")
            names = ["~" + n[len(home):] for n in names]
        return sorted(n + "/" if os.path.isdir(os.path.expanduser(n)) else n for n in names)


class Address(Word):
    """An IPv4 address, dotted (192.0.2.1); its value the address as the
    standard library writes it."""

    def __init__(self, field, usage):
        """Takes the field and the name."""
        self.field, self.usage = field, usage

    def parse(self, text):
        """The address, or ValueError naming the word."""
        try:
            return str(ipaddress.IPv4Address(text))
        except ValueError:
            raise ValueError(f"{self.usage}: {text!r} is no IPv4 address (dotted: 198.51.100.20)") from None


class Mac(Word):
    """A MAC address, six bytes in hex apart by colons
    (02:00:00:00:00:01); its value the text in lower case."""

    def __init__(self, field, usage):
        """Takes the field and the name."""
        self.field, self.usage = field, usage

    def parse(self, text):
        """The address, or ValueError naming the word."""
        if not GRAMMAR_MAC.fullmatch(text):
            raise ValueError(f"{self.usage}: {text!r} is no MAC address (02:00:00:00:00:01)")
        return text.lower()


class Optional:
    """Words a form may leave out, all together; their fields are then
    not set (the request's default)."""

    def __init__(self, *words):
        """Takes the words."""
        self.words = words


def in_range(usage, value, low, high, text, unit=""):
    """`value` if it is within `low` to `high` (None: no bound), else
    ValueError naming the word and the end it passes, with its `unit`."""
    if low is not None and value < low:
        raise ValueError(f"{usage}: {text} is below its least, {low}{unit}")
    if high is not None and value > high:
        raise ValueError(f"{usage}: {text} is above its most, {high}{unit}")
    return value


class Form:
    """One form of a command: its words, and the request it makes, by its
    field's name in ClientMessage.request. A form that makes no request
    has `run(session, values)` in its place, which does its work and
    returns the reply's fields (or None when it printed its own); `build`,
    where it is given, makes the request's fields from the words' values,
    else the values are the fields; `after(values, reply)`, where it is
    given, makes the reply's fields from the words' values and the reply,
    and does what the reply asks of this computer (a file written), else
    the reply's fields are written as they are."""

    def __init__(self, request, *items, build=None, run=None, after=None):
        """Takes the request (None for a form of the command line's own),
        the words, some of them Optional, and build or run, and after for
        a form that makes a request."""
        if (request is None) == (run is None) or (after and run):
            raise ValueError("a form makes a request or runs, one of the two, and only a request has an after")
        self.request, self.items, self.build, self.run, self.after = request, items, build, run, after
        # Every way the form may be typed: each Optional present or not.
        self.variants = [list(itertools.chain.from_iterable(v)) for v in itertools.product(
            *(([], list(i.words)) if isinstance(i, Optional) else ([i],) for i in items))]

    @property
    def usage(self):
        """The form's words as the synopsis writes them."""
        return " ".join(f"[{' '.join(w.usage for w in i.words)}]" if isinstance(i, Optional) else i.usage
                        for i in self.items)

    def match(self, words):
        """The words' values by field when `words` is a way of typing the
        form, else Mismatch with the reason of the variant that went
        furthest, and how far it went."""
        reason, furthest = GRAMMAR_WRONG_COUNT, -1
        for variant in self.variants:
            if len(variant) != len(words):
                continue
            values = {}
            for i, (word, text) in enumerate(zip(variant, words)):
                try:
                    value = word.parse(text)
                except ValueError as e:
                    if i > furthest:
                        reason, furthest = str(e), i
                    break
                if word.field:
                    values[word.field] = value
            else:
                return values
        raise Mismatch(reason, furthest)

    def words(self):
        """Every word of the form, each once."""
        return list({id(w): w for variant in self.variants for w in variant}.values())

    def check_fields(self):
        """ValueError when a word fills a field the request's message
        lacks, or a choice gives a value that is no name of its field's
        enumeration: the declaration checked against the descriptors. A
        form with `build` makes its fields itself, and is not checked."""
        if self.request is None or self.build:
            return
        message = pb.ClientMessage.DESCRIPTOR.fields_by_name[self.request].message_type
        for word in self.words():
            field = message.fields_by_name.get(word.field) if word.field else None
            if word.field and field is None:
                raise ValueError(f"{self.request} has no field {word.field}")
            if isinstance(word, Choice) and field.enum_type is not None:
                unknown = [v for v in word.choices.values() if v not in field.enum_type.values_by_name]
                if unknown:
                    raise ValueError(f"{self.request}.{word.field} has no value {', '.join(map(str, unknown))}")


class Command:
    """A command: its name, its forms and its aliases."""

    def __init__(self, name, forms, aliases):
        """Takes the name, the forms and the aliases."""
        self.name, self.forms, self.aliases = name, forms, aliases

    def usage(self):
        """The command's synopsis, a form a line."""
        return [f"{self.name} {f.usage}".rstrip() for f in self.forms]


def command_of(request):
    """The `command` option of the request `request`, from the protocol's
    descriptors; ValueError for a request the protocol does not have, or
    one no command makes."""
    field = pb.ClientMessage.DESCRIPTOR.fields_by_name.get(request)
    if field is None or field.containing_oneof is None or field.containing_oneof.name != GRAMMAR_REQUESTS:
        raise ValueError(f"the protocol has no request {request!r}")
    name = field.GetOptions().Extensions[pb.command]
    if not name:
        raise ValueError(f"the request {request} has no command option")
    return name


def command(*forms, name=None, aliases=()):
    """Declares a command of `forms`. Its name is the `command` option of
    the forms' requests; `name` is given only by a command whose forms
    make none. ValueError when the forms' requests name no command or two,
    or a name is given beside them, or the name is taken, or a form's
    words fill fields its request lacks (Form.check_fields)."""
    names = {command_of(f.request) for f in forms if f.request}
    for form in forms:
        form.check_fields()
    if len(names) > 1 or (names and name) or (not names and not name):
        raise ValueError(f"the forms of {name or names} name {sorted(names)}: a command has one name")
    declared = Command(name or names.pop(), forms, aliases)
    for word in (declared.name, *aliases):
        if word in COMMANDS:
            raise ValueError(f"the command {word} is declared twice")
        COMMANDS[word] = declared
    return declared


def commands():
    """The commands, each once, by name."""
    return sorted({c.name: c for c in COMMANDS.values()}.values(), key=lambda c: c.name)


def lookup(word):
    """The command of the word `word`; GrammarError for none."""
    if word not in COMMANDS:
        raise GrammarError(word, f"unknown command {word!r} (help lists them)")
    return COMMANDS[word]


def parse(words):
    """(command, form, values) of a line's `words`: the first form that
    takes them. GrammarError with the usage and the reason of the form
    that went furthest when none does, the first of them on a tie."""
    declared = lookup(words[0])
    best = Mismatch(GRAMMAR_WRONG_COUNT, -1)
    for form in declared.forms:
        try:
            return declared, form, form.match(words[1:])
        except Mismatch as e:
            if e.at > best.at:
                best = e
    raise GrammarError(declared.name, f"{best}; usage: " + "; ".join(declared.usage()))


def complete(words, prefix):
    """The completions of `prefix`, typed after `words`: a command's name
    first, then each word that a form of the command takes there, after
    the words before it as they were typed."""
    if not words:
        return sorted(w for w in COMMANDS if w.startswith(prefix))
    declared = COMMANDS.get(words[0])
    if declared is None:
        return []
    found = set()
    for form in declared.forms:
        for variant in form.variants:
            if len(variant) > len(words) - 1 and all(takes(w, t) for w, t in zip(variant, words[1:])):
                found.update(variant[len(words) - 1].candidates(prefix))
    return sorted(found)


def takes(word, text):
    """Whether `word` takes `text`."""
    try:
        word.parse(text)
    except ValueError:
        return False
    return True
