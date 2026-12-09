#
# report.py: the tools' one style for what a person reads on standard error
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
# The tools' one style (the rule book: one style for labels, colours, live
# lines and units), written once for zesdr, waterfall.py, console.py and
# the library: a line for a person goes to standard error, a label in a
# column of its own, as zesdr-play's, its text beside it and each further
# line, a command among them, indented below it. A label is cyan, an
# error's label, Error, red; a number is bold and its unit dim. A long
# step's progress is a live line on a terminal, redrawn by escape
# sequences, never by a carriage return, and a line whenever its phase
# changes elsewhere and with `plain`. Colour is used on a terminal that
# shows it (not TERM=dumb, no NO_COLOR), unless `plain` or WHEN never;
# always forces it. With `silent` nothing is written but an error. A
# wrong command line is refused in the same style: the usage, then its
# error (ArgumentParser).

import argparse
import os
import sys

REPORT_LABEL_WIDTH = 12                        # The labels' column, zesdr-play's.
# The styles of the tools' terminal output (zesdr-play's, fw_update's).
REPORT_BOLD, REPORT_DIM, REPORT_CYAN = "\033[1m", "\033[90m", "\033[36m"
REPORT_GREEN, REPORT_RED, REPORT_UNDERLINE = "\033[1;32m", "\033[1;31m", "\033[4m"
REPORT_RESET = "\033[0m"
# The live line redrawn by escape sequences, never by a carriage return:
# to the line's start, the line cleared.
REPORT_REDRAW = "\033[G\033[2K"
REPORT_BAR_CELLS = 20                          # The progress bar's width.
REPORT_ERROR = "Error"                         # An error's label.
REPORT_USAGE_STATUS = 2                        # A wrong command line's exit status, argparse's.


def colour_on(stream, plain, when):
    """Whether `stream` gets colour: `when` "always", or "auto" on a
    terminal that shows colour (not TERM=dumb, no NO_COLOR); never with
    `plain`."""
    if plain or when == "never":
        return False
    if when == "always":
        return True
    return stream.isatty() and not os.environ.get("NO_COLOR") and os.environ.get("TERM", "dumb") != "dumb"


class Style:
    """How a tool writes for a person: `plain` (no colour, no escape
    sequence, ASCII alone), `colour` (WHEN: auto, always or never),
    `silent` (nothing on standard error but an error). The streams are
    the process's."""

    def __init__(self, plain=False, colour="auto", silent=False):
        """Takes the options."""
        self.colour = {sys.stdout: colour_on(sys.stdout, plain, colour),
                       sys.stderr: colour_on(sys.stderr, plain, colour)}
        self.plain, self.silent = plain, silent
        self.phase = None                       # The progress shown last.
        self.live = False                       # A live line drawn on standard error.

    def paint(self, stream, text, style):
        """`text` in `style` where `stream` gets colour."""
        return f"{style}{text}{REPORT_RESET}" if self.colour.get(stream) and text else text

    def write(self, stream, text):
        """Writes `text` to `stream` after a live line is cleared."""
        self.clear_live()
        stream.write(text)
        stream.flush()

    def say(self, label, text, more=(), stream=None):
        """A message for a person under `label`, then each line of `more`
        indented to the text's column, on `stream` (standard error by
        default); nothing with `silent`."""
        if self.silent:
            return
        stream = stream or sys.stderr
        indent = " " * REPORT_LABEL_WIDTH
        self.write(stream, f"{self.label(stream, label, REPORT_CYAN)}{text}\n"
                           + "".join(f"{indent}{line}\n" for line in more))

    def error(self, text):
        """An error on standard error under the label Error, red; also
        with `silent`."""
        self.write(sys.stderr, f"{self.label(sys.stderr, REPORT_ERROR, REPORT_RED)}{text}\n")

    def progress(self, progress):
        """A long step's progress (the protocol's Progress: its phase, a
        fraction and the seconds left where it has them) on standard
        error: on a terminal a live line with its bar and the time left,
        redrawn; off a terminal and with `plain` a line whenever its phase
        changes."""
        if self.silent:
            return
        stream = sys.stderr
        if self.plain or not stream.isatty():
            if progress.phase != self.phase:
                self.phase = progress.phase
                self.say("Progress", progress.phase)
            return
        text = self.label(stream, "Progress", REPORT_CYAN) + progress.phase
        if progress.HasField("fraction"):
            text += "  " + self.bar(stream, progress.fraction)
        if progress.HasField("seconds_left"):
            text += "  " + self.figure(stream, str(progress.seconds_left), "s left")
        stream.write(REPORT_REDRAW + text)
        stream.flush()
        self.live = True

    def clear_live(self):
        """Clears a live progress line."""
        if self.live:
            sys.stderr.write(REPORT_REDRAW)
            sys.stderr.flush()
            self.live = False

    def done(self):
        """A step's end: its live line cleared, its phase forgotten, so
        that the next step's first phase is told."""
        self.clear_live()
        self.phase = None

    def bar(self, stream, fraction):
        """A bar of `fraction` (0 to 1) and its percentage: cells on a dim
        track in colour, else # and -."""
        cells = min(REPORT_BAR_CELLS, max(0, int(fraction * REPORT_BAR_CELLS)))
        if self.colour.get(stream):
            drawn = f"{REPORT_CYAN}{'█' * cells}{REPORT_DIM}{'░' * (REPORT_BAR_CELLS - cells)}{REPORT_RESET}"
        else:
            drawn = f"[{'#' * cells}{'-' * (REPORT_BAR_CELLS - cells)}]"
        return f"{drawn} {self.figure(stream, f'{fraction * 100:.0f}', '%')}"

    def label(self, stream, text, style):
        """`text` in the labels' column, in `style`."""
        return self.paint(stream, text, style) + " " * max(1, REPORT_LABEL_WIDTH - len(text))

    def figure(self, stream, number, unit):
        """A number in bold and its unit dim."""
        return self.paint(stream, number, REPORT_BOLD) + (" " + self.paint(stream, unit, REPORT_DIM) if unit else "")


def report(label, text, more=(), stream=None):
    """Writes `text` under `label`, then each line of `more` indented to
    the text's column, to `stream` (standard error by default), in the
    style (Style.say) with its colour where the stream shows it."""
    Style().say(label, text, more, stream)


class ArgumentParser(argparse.ArgumentParser):
    """argparse's parser, its own colours off, whose refusal of a command
    line is the tools' style: the usage, then the reason under Error, exit
    status 2."""

    def __init__(self, *args, **settings):
        """argparse's arguments; colour is the style's, not argparse's."""
        super().__init__(*args, **{**settings, "color": False})

    def error(self, message):
        """The usage and `message` on standard error; exits with
        REPORT_USAGE_STATUS."""
        self.print_usage(sys.stderr)
        Style().error(message)
        sys.exit(REPORT_USAGE_STATUS)
