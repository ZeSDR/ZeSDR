#
# main.py: the command line's entry: its options and its modes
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
# zesdr's entry: the options read, then one of its modes: one command,
# -i, -s FILE, `completion`, or a command's help page by `zesdr COMMAND
# --help`. The exit status is 0 for success, 1 for a failure (a
# command's, a script's, a connection's), 2 for a wrong command line (an
# address of --device, [server] device or ZESDR_ADDRESS that does not
# parse among them), 130 for a session ended by Ctrl-C. SIGTERM and
# SIGHUP (a program's terminate(), a terminal closed) end it as an
# exception does, so that the lease is given back (ARCH-108), with 128
# and the signal's number.

import os
import signal
import sys

from . import commands  # noqa: F401  (declares the commands)
from zesdr_client import settings
from zesdr_client.tomlfiles import Refused
from zesdr_client.transport import check_address
from zesdr_client.zesdr_constants import ZESDR_ADDRESS_VARIABLE

from . import completion, options, session
from .render import Output

MAIN_USAGE_STATUS = 2                          # A wrong command line, as argparse's.
MAIN_SETTINGS_TAKES = ("server", "radio")           # The settings files' tables zesdr takes.
MAIN_INTERRUPTED_STATUS = 130                  # 128 + SIGINT, as a shell reports it.
MAIN_HELP_FLAGS = ("-h", "--help")
MAIN_ENDING_SIGNALS = (signal.SIGTERM, signal.SIGHUP)
MAIN_SIGNAL_STATUS = 128                       # A signal's status, its number added.


def ended_by(signum, frame):
    """A handler of an ending signal: the run unwinds, its lease given
    back, and ends with 128 and the signal's number."""
    raise SystemExit(MAIN_SIGNAL_STATUS + signum)


def options_after(words):
    """The first of `words` after the command that is an option of
    zesdr's own, else None."""
    flags = set(options.flags())
    return next((w for w in words[1:] if w.partition("=")[0] in flags), None)


def main(argv=None):
    """Runs the command line on `argv` (sys.argv's by default) and
    returns its exit status."""
    for ending in MAIN_ENDING_SIGNALS:
        signal.signal(ending, ended_by)
    parser = options.parser()
    opts = parser.parse_args(argv)
    output = Output(opts.json, opts.plain, opts.color, opts.silent)
    words = opts.words

    # The command line's own words: the shell's completion, and a
    # command's help page by --help.
    if words[:1] == ["completion"]:
        return completion.main(words[1:], output)
    if len(words) > 1 and any(w in MAIN_HELP_FLAGS for w in words[1:]):
        words = ["help", words[0]]

    # One mode: one command, -i or -s FILE; zesdr's options before the
    # command.
    if sum((bool(words), opts.interactive, opts.script is not None)) != 1:
        parser.print_usage(sys.stderr)
        output.error("give a command, -i or -s FILE: one of them")
        return MAIN_USAGE_STATUS
    if options_after(words):
        parser.print_usage(sys.stderr)
        output.error(f"{options_after(words)}: zesdr's options go before the command")
        return MAIN_USAGE_STATUS

    # The settings files (ARCH-121), refused as a wrong command line is.
    try:
        opts.settings = settings.read(opts.config, MAIN_SETTINGS_TAKES)
    except Refused as e:
        output.error(str(e))
        return MAIN_USAGE_STATUS

    # ZESDR_ADDRESS, where neither --device nor [server] device takes its
    # place, refused at the start as they are (ARCH-101).
    variable = os.environ.get(ZESDR_ADDRESS_VARIABLE)
    if variable and not (opts.device or opts.settings.server.device):
        try:
            check_address(variable)
        except ValueError as e:
            output.error(f"{ZESDR_ADDRESS_VARIABLE}: {e}")
            return MAIN_USAGE_STATUS
    try:
        if opts.interactive:
            return session.interactive(opts, output)
        if opts.script is not None:
            return session.script(opts, output, opts.script)
        return session.one(opts, output, words)
    except KeyboardInterrupt:
        output.done()
        return MAIN_INTERRUPTED_STATUS
    except BrokenPipeError:
        # Standard output closed by its reader: nothing more is written,
        # also not at the interpreter's exit.
        os.dup2(os.open(os.devnull, os.O_WRONLY), sys.stdout.fileno())
        return 1
