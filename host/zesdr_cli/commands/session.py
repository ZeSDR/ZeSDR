#
# session.py: the session's commands: time, help, quit, key fingerprint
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
# The commands that need no radio domain: `time`, the server's clock (time_get,
# a watcher's read); `help`, the help pages; `quit` and `exit`, the session's
# end; `key fingerprint`, a public key's fingerprint, the name of its file in
# the board's keys/ (ARCH-104), computed here.

import hashlib
import sys
from pathlib import Path

from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey
from zesdr_client.board import BOARD_KEY
from zesdr_client.report import REPORT_CYAN

from .. import manpage
from ..grammar import COMMANDS, Choice, File, Form, Literal, Optional, command, commands

SESSION_PUBLIC_SUFFIX = ".pub"                 # The public key beside its private key file.


def show_help(session, values):
    """help: the commands, each with what it does, or the page of the
    command `values["command"]`: on a terminal man-page style; off a
    terminal or with --json as a reply, one JSON line, the commands with
    their `name` and `what`, or the command and its page's sections."""
    output = session.output
    if not output.pretty:
        if "command" in values:
            return {"command": values["command"], **manpage.fields(values["command"])}
        return {"commands": [{"name": name, "what": what}
                             for name, what in (manpage.name_line(c.name) for c in commands())]}
    if "command" in values:
        manpage.show(values["command"], output)
        return None
    lines = [output.label(sys.stdout, name, REPORT_CYAN) + what
             for name, what in (manpage.name_line(c.name) for c in commands())]
    manpage.page(lines + ["", "help COMMAND shows a command's page."], output)
    return None


def quit_session(session, values):
    """quit, exit: the session ends; its lease is given back."""
    session.end()


def fingerprint(session, values):
    """key fingerprint [FILE]: the SHA-256 of the OpenSSH Ed25519 public
    key in FILE (by default the login key's .pub: --key's, else the
    settings files' [server] key, else BOARD_KEY), in lower-case hex, as
    the board names its file. ValueError for a file that holds none."""
    named = session.options.key or session.options.settings.server.key
    login_key = Path(named).expanduser() if named else BOARD_KEY
    path = values.get("file") or login_key.with_name(login_key.name + SESSION_PUBLIC_SUFFIX)
    try:
        key = serialization.load_ssh_public_key(path.read_bytes())
    except (ValueError, TypeError) as e:
        raise ValueError(f"{path} holds no OpenSSH public key: {e}") from e
    if not isinstance(key, Ed25519PublicKey):
        raise ValueError(f"{path} holds no Ed25519 key")
    raw = key.public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
    return {"fingerprint": hashlib.sha256(raw).hexdigest()}


command(Form("time_get"))
command(Form(None, Optional(Choice("command", lambda: {w: c.name for w, c in COMMANDS.items()}, "COMMAND")),
             run=show_help), name="help")
command(Form(None, run=quit_session), name="quit", aliases=("exit",))
command(Form(None, Literal("fingerprint"), Optional(File("file", "FILE")), run=fingerprint), name="key")
