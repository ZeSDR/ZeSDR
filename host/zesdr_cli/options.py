#
# options.py: the command line's options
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
# The options of zesdr, declared once,
# here: the parser is made from them, and the shell's completion offers
# them with their values. The connection's options follow ARCH-101's
# order: the option, else the settings files' [server], else
# ZESDR_ADDRESS, else the default. -c FILE, repeatable, names the settings
# files (ARCH-121), whose [server] and [radio] zesdr takes: with [radio],
# the radio is set up before the command or the session; a name without a
# / that names no file is the shipped take of that name.

import argparse

from zesdr_client.report import ArgumentParser
from zesdr_client.settings import located
from zesdr_client.transport import check_address, check_fingerprint


def checked(check):
    """An argparse type of `check` (a function that returns the value or
    raises ValueError), so that a value it refuses is a wrong command
    line, refused before anything connects."""
    def take(text):
        """The value `text`, checked."""
        try:
            return check(text)
        except ValueError as e:
            raise argparse.ArgumentTypeError(str(e)) from None
    return take


# Each option: its flags, and argparse's settings. An option whose
# metavar is FILE completes file names; one with choices, its choices.
OPTIONS = (
    (("-d", "--device"), {"metavar": "ADDRESS", "type": checked(check_address),
                          "help": "the radio server: HOST (port 443), HOST:PORT, or a Unix socket's path; else "
                                  "the settings files' [server] device, else ZESDR_ADDRESS, else this machine"}),
    (("--key",), {"metavar": "FILE", "help": "the OpenSSH Ed25519 key that logs in (~/.ssh/id_ed25519); "
                                             "ZESDR_TOKEN's token logs in in its place"}),
    (("--fingerprint",), {"metavar": "FINGERPRINT", "type": checked(check_fingerprint), "help": "pins a board not pinned yet by its certificate's "
                                                       "fingerprint, read on its console or over SSH; one that "
                                                       "is not the board's is refused, pinned or not"}),
    (("-c", "--config"), {"metavar": "FILE", "action": "append", "default": [], "type": located,
                          "help": "a settings file, TOML: its [server] gives the board and the login, its "
                                  "[radio] sets the radio up first; repeatable, a later file replacing what an "
                                  "earlier one set; a name without a / that names no file is the shipped take "
                                  "of that name (-c spectrumengine-gnss.toml)"}),
    (("--json",), {"action": "store_true", "help": "every reply as a JSON line, also on a terminal"}),
    (("--plain",), {"action": "store_true", "help": "no colour, no escape sequences and no pager"}),
    (("--color",), {"metavar": "WHEN", "choices": ("auto", "always", "never"), "default": "auto",
                    "help": "colour: auto (on a terminal that shows it), always or never"}),
    (("--silent",), {"action": "store_true", "help": "nothing on standard error but a failure; the replies stay on standard output"}),
    (("-i",), {"dest": "interactive", "action": "store_true",
               "help": "a session: commands from standard input, one a line"}),
    (("-s",), {"dest": "script", "metavar": "FILE",
               "help": "a session of the commands in FILE, stopping at the first failure"}),
)
OPTIONS_USAGE = """zesdr [OPTION...] COMMAND [WORD...]
       zesdr [OPTION...] -i
       zesdr [OPTION...] -s FILE
       zesdr completion bash"""
OPTIONS_EPILOG = ("A command's words are its help page's: zesdr help lists the commands, zesdr help "
                  "COMMAND (or zesdr COMMAND --help) shows one. A session holds the radio's lease "
                  "for its whole run; one command takes it only for a request that changes something.")


def parser():
    """The command line's parser: the options, and the command's words
    after them."""
    # The tools' style's parser: a wrong command line refused as every
    # tool refuses it.
    made = ArgumentParser(prog="zesdr", usage=OPTIONS_USAGE, epilog=OPTIONS_EPILOG,
                          description="The radio server's command line.")
    for flags, settings in OPTIONS:
        made.add_argument(*flags, **settings)
    made.add_argument("words", nargs=argparse.REMAINDER, help=argparse.SUPPRESS)
    return made


def takes_value(flag):
    """The settings of the option `flag` when it takes a value, else
    None (a switch, or no option)."""
    for flags, settings in OPTIONS:
        if flag in flags and settings.get("action") != "store_true":
            return settings
    return None


def flags():
    """Every option's flags."""
    return [f for flags, _ in OPTIONS for f in flags]
