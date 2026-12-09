#!/usr/bin/env python3
#
# console.py: files to and from the board, commands and provisioning over
# its serial console, through the shell that runs there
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
# The board's console (default /dev/ttyUSB0, 115200 baud) lands in zesdr's
# shell (REQ-BRD-006). This tool types into that shell and needs nothing
# on the board but BusyBox's base64, md5sum and stty (REQ-BRD-007):
#
#   console.py push FILE REMOTE [--sudo] [--mode 0644]
#   console.py pull REMOTE FILE [--sudo]
#   console.py run 'COMMAND'
#   console.py provision [--key ~/.ssh/id_ed25519.pub] [--no-seed]
#                        [--web-password]
#
# How: the shell's echo is turned off for the session (stty -echo), so
# nothing typed comes back. A command ends with a marker line carrying its
# exit status, read within the command's one time limit. A pushed file goes
# as base64 in chunks of CONSOLE_CHUNK bytes, each `base64 -d >> part` with
# its data and a Ctrl-D, acknowledged before the next: the line has no flow
# control, and the board's terminal buffer holds 4 KiB. The part is in the
# board's $TMPDIR, /tmp when it is unset. Then md5sum on the board must
# match the file's, and the part is moved into place (`sudo install` for
# root's files, with --sudo). A pulled file comes as `base64` output,
# checked the same way, into a local file made new.
#
# provision writes what a board needs from outside (REQ-BRD-006):
#   - a random seed from this host's generator into
#     /persistent/etc/random-seed, of the size the board's S15seed saves
#     (its SEED_BYTES, read from the overlay in this checkout), mixed into
#     the board's generator at once, and the SSH host key made if there is
#     none (manufacturing test does the same);
#   - with --key, an SSH public key appended to zesdr's
#     ~/.ssh/authorized_keys (in the persistent store), if not there yet;
#   - with --web-password, the radio server's web password, the card's
#     (ARCH-109): the line given on standard input, or, where that is a
#     terminal, a random one of CONSOLE_WEB_PASSWORD_GROUPS groups of
#     CONSOLE_WEB_PASSWORD_GROUP characters of CONSOLE_WEB_PASSWORD_ALPHABET
#     (ARCH-109), printed for the card's label. A given one is refused,
#     before any step of the provisioning, unless it is printable and at
#     most CONSOLE_WEB_PASSWORD_SIZE characters: the board's line
#     discipline would edit a control character, or cut a long line, and
#     the card would get another password than the label's. It is set
#     through the image's wrapper, `sudo zesdr-credential password set`,
#     which takes it from a pipe on its standard input, so that it is
#     neither on a command line nor echoed; the server must run.
#
# The results go to standard output: a command's output, the file made, what
# was provisioned, or, with a web password made here, that password alone,
# the summary then on standard error; progress (a live line on a terminal)
# and messages go to standard error, each under its label, an error under
# Error, in the tools' one style (zesdr_client.report), and with --silent
# only the errors. Ctrl-C ends a command with status 130, saying what it
# leaves. The console must be free (no screen or similar on it).

import argparse
import base64
import hashlib
import os
import re
import secrets
import shlex
import sys
import time
from pathlib import Path

from zesdr_client._pb.zesdr_pb2 import Progress
from zesdr_client.report import ArgumentParser, Style

CONSOLE_REPOSITORY = Path(__file__).resolve().parents[1]

CONSOLE_PORT = "/dev/ttyUSB0"
CONSOLE_BAUD = 115200
CONSOLE_WRITE_TIMEOUT_S = 2         # A write sent, at most: a port that does not send fails.
CONSOLE_CHUNK = 3072                # Raw bytes per chunk: 4096 base64 characters.
CONSOLE_LINE = 76                   # base64 characters per line.
CONSOLE_SEED_SCRIPT = (CONSOLE_REPOSITORY / "target" / "zesdr-linux" / "external" / "board" / "common" /
                       "rootfs-overlay" / "etc" / "init.d" / "S15seed")
CONSOLE_SEED = "/persistent/etc/random-seed"
CONSOLE_HOST_KEY = "/persistent/etc/dropbear/dropbear_ed25519_host_key"
CONSOLE_EOT = b"\x04"               # Ctrl-D: end of input at a line's start.
CONSOLE_WEB_PASSWORD_SET = "sudo zesdr-credential password set"
# A web password made here: characters that cannot be mistaken for each
# other on a label, in groups (ARCH-109).
CONSOLE_WEB_PASSWORD_ALPHABET = "abcdefghjkmnpqrstuvwxyz23456789"
CONSOLE_WEB_PASSWORD_GROUPS = 4
CONSOLE_WEB_PASSWORD_GROUP = 4
CONSOLE_WEB_PASSWORD_SIZE = 1024    # Characters at most, as the server's credential call takes.
CONSOLE_MODE = re.compile(r"[0-7]{3,4}")    # A file's mode: three or four octal digits.
CONSOLE_INTERRUPTED_STATUS = 130    # 128 + SIGINT, as a shell reports it.
# What a command cut by Ctrl-C may leave, wherever the cut fell: push
# removes a part it made on the board on the way out, pull its local
# file, and a command run there is not stopped.
CONSOLE_INTERRUPTED = {"push": "a part file it made on the board is removed, and the file is written only if "
                               "its install had run",
                       "pull": "no local file left",
                       "run": "the command, if it was sent, may still run on the board",
                       "provision": "the steps it finished stay done; run it again"}


class ConsoleError(Exception):
    """The shell on the console did not answer as expected."""


def seed_bytes():
    """The random seed's size: the board's S15seed's SEED_BYTES, read from
    the overlay in this checkout, its one source. ConsoleError when the
    script sets none."""
    found = re.search(r"^SEED_BYTES=(\d+)\b", CONSOLE_SEED_SCRIPT.read_text(), re.M)
    if not found:
        raise ConsoleError(f"{CONSOLE_SEED_SCRIPT}: no SEED_BYTES")
    return int(found.group(1))


class Console:
    """zesdr's shell on the board's console. `port` is a pyserial port, or
    anything with read(n) (returning what has arrived, maybe nothing),
    write(data) and reset_input_buffer()."""

    def __init__(self, port, timeout=10.0):
        """The shell on `port`, each command given `timeout` seconds."""
        self.port, self.timeout = port, timeout

    def __enter__(self):
        """The shell found, its echo off, the board's directory for files
        under way known ($TMPDIR, else /tmp); ConsoleError if none
        answers."""
        self.port.write(b"\n")
        time.sleep(0.2)
        self.port.reset_input_buffer()
        try:
            self.run("stty -echo", timeout=5)
        except ConsoleError as e:
            raise ConsoleError(f"no shell answers on the console ({e})") from None
        self.tmp = self.run('printf %s "${TMPDIR:-/tmp}"').decode()
        return self

    def __exit__(self, *exc):
        """The shell's echo on again, as far as it still answers."""
        try:
            self.run("stty echo", timeout=5)
        except ConsoleError:
            pass

    def _marker(self):
        """A marker the shell prints but whose typed form differs: the
        command has it split in two quoted halves."""
        token = secrets.token_hex(6)
        return f"__{token}__".encode(), f"__{token[:6]}\"\"{token[6:]}__"

    def run(self, command, data=b"", timeout=None, check=True):
        """Runs `command` (its input `data`, then Ctrl-D, if any); its
        output as bytes. A non-zero exit status raises, unless check is
        false; the status is in `self.status`. ConsoleError when the
        answer does not come within `timeout` (else the console's) seconds,
        or its status is no number."""
        # The command's output is what comes between two markers, the
        # second followed by the status and its line's end, all within one
        # time limit. Whatever arrives before the first is not its: the
        # shell's prompt, which may come late, and the typed line while
        # echo is still on. The command runs in a shell of its own,
        # `sh -c` with the command quoted as one word: one that exits
        # (`exit 3`) ends that shell, its status the command's, and a `#`
        # or an open quote in it stays inside it, so that the console's
        # shell always reads a whole line.
        (first, typed_first), (last, typed_last) = self._marker(), self._marker()
        self.port.write(f"echo {typed_first}; sh -c {shlex.quote(command)}; echo {typed_last} $?\n".encode()
                        + data + (CONSOLE_EOT if data else b""))
        limit = timeout or self.timeout
        out, end = b"", time.monotonic() + limit
        marker = last + b" "
        while marker not in out or b"\n" not in out.split(marker, 1)[1]:
            if time.monotonic() > end:
                raise ConsoleError(f"no answer to {command!r} within {limit} s")
            out += self.port.read(4096) or b""
        out, rest = out.split(marker, 1)
        status = rest.split(b"\n", 1)[0].strip()
        if not status.isdigit():
            raise ConsoleError(f"{command!r}: its status is no number: {status!r}")
        self.status = int(status)
        out = out.replace(b"\r\n", b"\n").split(first + b"\n", 1)[-1]
        if check and self.status:
            raise ConsoleError(f"{command!r} exited with {self.status}: "
                               f"{out.decode('utf-8', 'replace').strip()}")
        return out

    def md5(self, remote, sudo=False):
        """The MD5 sum of the board's file `remote` (with sudo if asked), or
        "" when there is none."""
        out = self.run(f"{'sudo ' if sudo else ''}md5sum {shlex.quote(remote)}")
        return out.split()[0].decode() if out.split() else ""

    def push(self, content, remote, sudo=False, mode=None, progress=None):
        """Writes bytes `content` to the board's file `remote`, with the
        mode `mode` (three or four octal digits, checked) if given;
        `progress(offset, size)` called after each chunk."""
        if mode is not None and not CONSOLE_MODE.fullmatch(mode):
            raise ConsoleError(f"not a mode: {mode!r}")
        path = f"{self.tmp}/.console-{secrets.token_hex(4)}"
        part = shlex.quote(path)
        self.run(f": > {part}")
        try:
            for i in range(0, len(content), CONSOLE_CHUNK):
                text = base64.b64encode(content[i:i + CONSOLE_CHUNK]).decode()
                lines = "".join(text[j:j + CONSOLE_LINE] + "\n" for j in range(0, len(text), CONSOLE_LINE))
                self.run(f"base64 -d >> {part}", data=lines.encode())
                if progress:
                    progress(i, min(CONSOLE_CHUNK, len(content) - i))
            if self.md5(path) != hashlib.md5(content).hexdigest():
                raise ConsoleError(f"{remote}: the board's copy differs (MD5)")
            q = shlex.quote(remote)
            if sudo:
                self.run(f"sudo install -m {mode or '0644'} {part} {q}")
            else:
                self.run(f"mv {part} {q}" + (f" && chmod {mode} {q}" if mode else ""))
        finally:
            self.run(f"rm -f {part}", check=False)

    def pull(self, remote, sudo=False):
        """The board's file `remote` as bytes."""
        text = self.run(f"{'sudo ' if sudo else ''}base64 {shlex.quote(remote)}", timeout=600)
        content = base64.b64decode(b"".join(text.split()))
        if self.md5(remote, sudo) != hashlib.md5(content).hexdigest():
            raise ConsoleError(f"{remote}: the copy read differs (MD5)")
        return content

    def provision(self, key=None, seed=True, web_password=None):
        """The random seed and, given, an SSH public key and the web
        password; a summary, which does not hold the password. ConsoleError
        when a step fails: nothing is reported as done that was not. A web
        password that cannot be set is refused before any step."""
        if web_password is not None:
            check_web_password(web_password)
        done = []
        if seed:
            size = seed_bytes()
            self.push(os.urandom(size), CONSOLE_SEED, sudo=True, mode="0600")
            self.run(f"sudo sh -c {shlex.quote(f'cat {CONSOLE_SEED} > /dev/urandom')}")
            self.run(f"sudo sh -c {shlex.quote(f'[ -s {CONSOLE_HOST_KEY} ] || dropbearkey -t ed25519 -f {CONSOLE_HOST_KEY} >/dev/null 2>&1')}",
                     timeout=60)
            fingerprint = self.run(f"sudo dropbearkey -y -f {CONSOLE_HOST_KEY}").decode()
            done.append(f"random seed: {size} bytes in {CONSOLE_SEED}")
            line = next((l for l in fingerprint.splitlines() if "fingerprint" in l.lower()), "")
            done.append(f"host key: {line.strip() or CONSOLE_HOST_KEY}")
        if key is not None:
            line = key.strip().splitlines()[0] if key.strip() else ""
            if not line.startswith(("ssh-", "ecdsa-", "sk-")):
                raise ConsoleError("not an SSH public key")
            # The key appended once; the chain's status kept past the
            # removal of the key's part.
            path = f"{self.tmp}/.console-key-{secrets.token_hex(4)}"
            part = shlex.quote(path)
            self.push((line + "\n").encode(), path)
            self.run(f"mkdir -p ~/.ssh && chmod 0700 ~/.ssh && touch ~/.ssh/authorized_keys && "
                     f"chmod 0600 ~/.ssh/authorized_keys && "
                     f"{{ grep -qxFf {part} ~/.ssh/authorized_keys || cat {part} >> ~/.ssh/authorized_keys; }}; "
                     f"status=$?; rm -f {part}; [ $status -eq 0 ]")
            done.append(f"SSH key: {' '.join(line.split()[:1] + line.split()[2:3])} in zesdr's authorized_keys")
        if web_password is not None:
            self.set_web_password(web_password)
            done.append("web password: set on the card")
        return done

    def set_web_password(self, password):
        """Sets the radio server's web password through the image's wrapper:
        `cat` takes it from the console, whose echo is off, and pipes it to
        the wrapper, which refuses a terminal."""
        check_web_password(password)
        self.run(f"cat | {CONSOLE_WEB_PASSWORD_SET}", data=(password + "\n").encode(), timeout=60)


def check_web_password(password):
    """Refuses, with ConsoleError, a web password that is empty, holds a
    character that is not printable (a control character, a line's end) or
    is longer than CONSOLE_WEB_PASSWORD_SIZE."""
    if not password or not password.isprintable() or len(password) > CONSOLE_WEB_PASSWORD_SIZE:
        raise ConsoleError(f"a web password is 1 to {CONSOLE_WEB_PASSWORD_SIZE} printable characters")


def make_web_password():
    """A random web password for the card's label: CONSOLE_WEB_PASSWORD_GROUPS
    groups of CONSOLE_WEB_PASSWORD_GROUP characters of CONSOLE_WEB_PASSWORD_ALPHABET,
    joined by dashes."""
    return "-".join("".join(secrets.choice(CONSOLE_WEB_PASSWORD_ALPHABET) for _ in range(CONSOLE_WEB_PASSWORD_GROUP))
                    for _ in range(CONSOLE_WEB_PASSWORD_GROUPS))


def web_password_input(stdin):
    """The web password to set: the first line of `stdin` when it is no
    terminal, else a random one, with whether it was made here."""
    if stdin.isatty():
        return make_web_password(), True
    return stdin.readline().rstrip("\r\n"), False


def open_port(path):
    """The serial console at `path`, at the board's rate, a write bounded
    by CONSOLE_WRITE_TIMEOUT_S."""
    import serial
    return serial.Serial(path, CONSOLE_BAUD, timeout=0.05, write_timeout=CONSOLE_WRITE_TIMEOUT_S)


def mode(text):
    """A file's mode for --mode: three or four octal digits (argparse's
    type)."""
    if not CONSOLE_MODE.fullmatch(text):
        raise argparse.ArgumentTypeError(f"not three or four octal digits: {text!r}")
    return text


def push(console, a):
    """push: the local file to the board, its progress on standard error;
    the board's file made is the result."""
    content = Path(a.local).read_bytes()
    start = time.monotonic()
    style = Style(silent=a.silent)
    try:
        console.push(content, a.remote, a.sudo, a.mode,
                     progress=lambda offset, size: style.progress(
                         Progress(phase="push", fraction=(offset + size) / max(len(content), 1))))
    finally:
        style.done()
    print(a.remote)
    style.say("Pushed", f"{a.remote}: {len(content)} bytes in {time.monotonic() - start:.1f} s, MD5 checked")


def pull(console, a):
    """pull: the board's file into a new local file, the result. A write
    that fails, by an OSError or anything else, leaves no file and raises
    on."""
    content = console.pull(a.remote, a.sudo)
    f = open(a.local, "xb")
    try:
        with f:
            f.write(content)
    except BaseException:
        os.unlink(a.local)
        raise
    print(a.local)
    Style(silent=a.silent).say("Pulled", f"{a.local}: {len(content)} bytes, MD5 checked")


def main(argv=None):
    """The command line (`argv`, else sys.argv): the subcommand run; the
    exit status: run's the command's, else 0, 1 on an error, 130 for
    Ctrl-C (CONSOLE_INTERRUPTED says what it leaves)."""
    p = ArgumentParser(description="Files, commands and provisioning over the board's "
                                "serial console.")
    p.add_argument("--port", default=CONSOLE_PORT, help=f"the console (default {CONSOLE_PORT})")
    p.add_argument("--silent", action="store_true", help="nothing on standard error but errors")
    sub = p.add_subparsers(dest="cmd", required=True)
    s = sub.add_parser("push", help="send a file to the board")
    s.add_argument("local")
    s.add_argument("remote")
    s.add_argument("--sudo", action="store_true", help="write it as root (sudo install)")
    s.add_argument("--mode", type=mode, help="its mode, three or four octal digits, e.g. 0644")
    s = sub.add_parser("pull", help="fetch a file from the board into a new local file")
    s.add_argument("remote")
    s.add_argument("local")
    s.add_argument("--sudo", action="store_true", help="read it as root")
    s = sub.add_parser("run", help="run a shell command on the board")
    s.add_argument("command")
    s = sub.add_parser("provision", help="random seed, SSH key and web password")
    s.add_argument("--key", help="an SSH public key file for zesdr's authorized_keys")
    s.add_argument("--no-seed", action="store_true", help="leave the random seed as it is")
    s.add_argument("--web-password", action="store_true",
                   help="set the radio server's web password: the line on standard input, or a "
                        "random one, printed for the card's label, when that is a terminal")
    a = p.parse_args(argv)

    try:
        # A local file to make is refused before the console is touched,
        # and again when it is made (pull()).
        if a.cmd == "pull" and os.path.lexists(a.local):
            raise FileExistsError(f"{a.local}: exists")
        with Console(open_port(a.port)) as console:
            if a.cmd == "push":
                push(console, a)
            elif a.cmd == "pull":
                pull(console, a)
            elif a.cmd == "run":
                sys.stdout.buffer.write(console.run(a.command, check=False, timeout=600))
                return console.status
            else:
                key = open(os.path.expanduser(a.key)).read() if a.key else None
                password, made = web_password_input(sys.stdin) if a.web_password else (None, False)
                style = Style(silent=a.silent)
                for line in console.provision(key, seed=not a.no_seed, web_password=password):
                    if made:
                        style.say("Provisioned", line)
                    else:
                        print(line)
                if made:
                    print(password)
    except (ConsoleError, OSError) as e:
        Style().error(str(e))
        return 1
    except KeyboardInterrupt:
        Style().error(f"{a.cmd}: interrupted by Ctrl-C; {CONSOLE_INTERRUPTED[a.cmd]}")
        return CONSOLE_INTERRUPTED_STATUS
    return 0


if __name__ == "__main__":
    sys.exit(main())
