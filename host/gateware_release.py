#!/usr/bin/env python3
#
# gateware_release.py: the gateware's releases that zesdr.org publishes,
# listed as a table, or one version's tarballs fetched into a release
# directory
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
# The gateware's releases, from zesdr.org's index, bitstreams.json
# (ARCH-139): a file each, its name zesdr-gateware-<board>-<version>.tar.bz2
# (a build that leaves features out: <board>-without-<names>-<version>),
# its size, its time, its SHA-256 and its URL.
#
# Given no VERSION, the releases are written to standard output as a table,
# the newest version first; a VERSION or a BOARD the index does not have is
# refused, the table following on standard error. Given VERSION, its
# tarball of each BOARD, or of every board the index has for it, is
# fetched into DIR (-o), checked
# against the size and the SHA-256 the index gives, and its line added to
# DIR's SHA256SUMS: DIR is the directory ZESDR_RELEASE_PATH names to the
# build. DIR goes to standard output, what is done to standard error.
#
# What the index claims is checked before anything is fetched: its size,
# its form, each file's fields in their types and ranges, a URL that is
# https. A tarball already in DIR that matches is kept; one that does not,
# and a line of SHA256SUMS that names another SHA-256, are refused before
# anything is fetched, and DIR is left as it was. A tarball is fetched into
# a part file beside it, removed on every failure, Ctrl-C among them, and
# moved into place only when whole and matching; SHA256SUMS is written new
# and renamed over the old.
#
# The style is the tools' (zesdr_client/report.py), loaded by its path
# alone, so that the tool needs Python's standard library and nothing that
# a build makes.

import argparse
import hashlib
import json
import os
import re
import sys
import urllib.parse
import urllib.request
from datetime import datetime, timezone
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent / "zesdr_client"))
from report import (REPORT_BOLD, REPORT_CYAN, REPORT_DIM, REPORT_GREEN,  # noqa: E402
                    ArgumentParser, Style)

GATEWARE_INDEX_URL = "https://zesdr.org/bitstreams.json"
GATEWARE_INDEX_SIZE = 1 << 20                  # The most the index may hold.
GATEWARE_TARBALL_SIZE = 1 << 30                # The most a tarball may claim.
GATEWARE_CHUNK_SIZE = 1 << 16                  # A read of a tarball.
GATEWARE_TIMEOUT = 30                          # Seconds a connection may stand still.
GATEWARE_SUMS = "SHA256SUMS"
GATEWARE_NAME = re.compile(r"zesdr-gateware-(?P<board>[a-z0-9_]+)"
                           r"(?:-without(?P<without>(?:-[a-z][a-z0-9_]*)+?))?"
                           r"-(?P<version>[0-9][0-9A-Za-z.+~-]*)\.tar\.bz2")
GATEWARE_SHA256 = re.compile(r"[0-9a-f]{64}")
GATEWARE_SHORT_SHA256 = 12                     # The digits of a SHA-256 the table shows.
GATEWARE_HEADINGS = ("Version", "Board", "Built (UTC)", "Size", "SHA-256")
GATEWARE_INTERRUPTED = 130                     # The exit status after Ctrl-C, a shell's.


class GatewareError(Exception):
    """A refusal: an index, a release or a directory that is not as it
    must be. Its text says what, for a person."""


class MissingRelease(GatewareError):
    """A refusal of a version or a board the index does not have: the
    table of what it has follows it."""


class Release:
    """One tarball of the index: `name`, `board`, `without` (the features
    left out, space-separated, or ""), `version`, `size` in bytes,
    `built` (an aware datetime), `sha256` (lower-case hex) and `url`
    (absolute, https)."""

    def __init__(self, name, match, size, built, sha256, url):
        """Takes the fields; `match` is GATEWARE_NAME's match of `name`."""
        self.name, self.size, self.built, self.sha256, self.url = name, size, built, sha256, url
        self.board, self.version = match["board"], match["version"]
        self.without = " ".join((match["without"] or "").split("-")).strip()


def fetch_index(url):
    """The index at `url`, as bytes; refused above GATEWARE_INDEX_SIZE."""
    with urllib.request.urlopen(url, timeout=GATEWARE_TIMEOUT) as response:
        data = response.read(GATEWARE_INDEX_SIZE + 1)
    if len(data) > GATEWARE_INDEX_SIZE:
        raise GatewareError(f"{url}: the index is larger than {GATEWARE_INDEX_SIZE} bytes")
    return data


def parse_index(data, url):
    """The releases of the index `data`, fetched from `url`, which its
    files' URLs are relative to. A file whose name is no gateware
    release's is passed over; anything else not as the index's form
    says refuses the whole index."""
    # The index's form: an object whose files are a list.
    try:
        index = json.loads(data)
    except ValueError as e:
        raise GatewareError(f"{url}: not JSON ({e})") from e
    files = index.get("files") if isinstance(index, dict) else None
    if not isinstance(files, list):
        raise GatewareError(f"{url}: no list of files")

    # Each file, its fields checked, every name once.
    releases, names = [], set()
    for entry in files:
        release = parse_file(entry, url)
        if release is None:
            continue
        if release.name in names:
            raise GatewareError(f"{url}: {release.name} is listed twice")
        names.add(release.name)
        releases.append(release)
    return releases


def parse_file(entry, url):
    """The release that the index's `entry` describes, None where its
    name is no gateware release's; refused where a field is missing or
    out of its type or range."""
    # The fields' types.
    if not isinstance(entry, dict):
        raise GatewareError(f"{url}: a file that is no object")
    name, size, built = entry.get("name"), entry.get("size"), entry.get("modified")
    sha256, where = entry.get("sha256"), entry.get("url")
    if not all(isinstance(v, str) for v in (name, built, sha256, where)):
        raise GatewareError(f"{url}: a file without its name, modified, sha256 or url")
    match = GATEWARE_NAME.fullmatch(name)
    if match is None:
        return None

    # Their ranges: the size, the SHA-256, the time and the URL.
    if not isinstance(size, int) or isinstance(size, bool) or not 0 < size <= GATEWARE_TARBALL_SIZE:
        raise GatewareError(f"{url}: {name}: a size of {size!r} bytes")
    if not GATEWARE_SHA256.fullmatch(sha256):
        raise GatewareError(f"{url}: {name}: a SHA-256 of {sha256!r}")
    try:
        built = datetime.fromisoformat(built)
    except ValueError as e:
        raise GatewareError(f"{url}: {name}: a time of {built!r}") from e
    if built.tzinfo is None:
        raise GatewareError(f"{url}: {name}: a time without its zone, {entry['modified']!r}")
    where = urllib.parse.urljoin(url, where)
    if urllib.parse.urlsplit(where).scheme != "https":
        raise GatewareError(f"{url}: {name}: a URL that is not https, {where}")
    return Release(name, match, size, built.astimezone(timezone.utc), sha256, where)


def version_key(version):
    """A key that orders versions as their numbers do: 0.10 after 0.9."""
    return [(int(part), "") if part.isdigit() else (-1, part) for part in re.findall(r"\d+|\D+", version)]


def table(releases, style, stream):
    """The releases as a table of ASCII rules, the newest version first,
    then by board, coloured where `stream` shows colour."""
    # The rows, as plain text, and each cell's style.
    releases = sorted(releases, key=lambda r: (r.board, r.without))
    releases.sort(key=lambda r: version_key(r.version), reverse=True)
    rows = [(r.version, r.board + (f" without {r.without}" if r.without else ""),
             r.built.strftime("%Y-%m-%d %H:%M"), f"{r.size / 1000:.0f} kB",
             r.sha256[:GATEWARE_SHORT_SHA256]) for r in releases]
    styles = (REPORT_GREEN, REPORT_BOLD, "", REPORT_BOLD, REPORT_DIM)
    widths = [max(len(row[i]) for row in [GATEWARE_HEADINGS] + rows) for i in range(len(GATEWARE_HEADINGS))]

    # The rules, the headings and the rows, a cell padded before it is
    # painted, so that colour takes no width.
    def line(cells, cell_styles):
        """One row: each cell padded to its column and painted."""
        return "| " + " | ".join(style.paint(stream, c.ljust(w), s)
                                 for c, w, s in zip(cells, widths, cell_styles)) + " |\n"
    rule = "+" + "+".join("-" * (w + 2) for w in widths) + "+\n"
    text = rule + line(GATEWARE_HEADINGS, (REPORT_CYAN,) * len(widths)) + rule
    text += "".join(line(row, styles) for row in rows)
    return text + (rule if rows else "")


def choose(releases, version, boards):
    """The full builds of `version`: of each of `boards`, or of every
    board the index has for it; refused where one is missing."""
    builds = {r.board: r for r in releases if r.version == version and not r.without}
    if not builds:
        raise MissingRelease(f"no release {version} in {GATEWARE_INDEX_URL}")
    missing = [b for b in boards if b not in builds]
    if missing:
        raise MissingRelease(f"no release {version} for {', '.join(missing)}")
    return [builds[b] for b in boards] if boards else [builds[b] for b in sorted(builds)]


def read_sums(directory):
    """DIR's SHA256SUMS as name to SHA-256, in its order; {} where there
    is none."""
    path = directory / GATEWARE_SUMS
    if not path.exists():
        return {}
    sums = {}
    for line in path.read_text().splitlines():
        digest, _, name = line.partition("  ")
        sums[name.lstrip("*")] = digest
    return sums


def sha256_of(path):
    """The SHA-256 of the file at `path`, as lower-case hex."""
    digest = hashlib.sha256()
    with open(path, "rb") as f:
        while chunk := f.read(GATEWARE_CHUNK_SIZE):
            digest.update(chunk)
    return digest.hexdigest()


def check(chosen, directory, sums):
    """Refuses before anything is fetched: a tarball in `directory`, or
    a line of its SHA256SUMS (`sums`), that names another SHA-256 than
    the index's. Returns the releases still to be fetched."""
    wanted = []
    for release in chosen:
        if sums.get(release.name, release.sha256) != release.sha256:
            raise GatewareError(f"{directory / GATEWARE_SUMS} names another SHA-256 for {release.name}: "
                                "give another directory")
        path = directory / release.name
        if not path.exists():
            wanted.append(release)
        elif sha256_of(path) != release.sha256:
            raise GatewareError(f"{path} is another file than the index's {release.name}: give another directory")
    return wanted


def fetch(release, directory, style):
    """Fetches `release` into `directory`, through a part file that is
    moved into place only when it holds the size and SHA-256 the index
    gives, and is removed otherwise."""
    part = directory / (release.name + ".part")
    try:
        # The tarball, read in chunks, its size bounded by the index's.
        digest, size = hashlib.sha256(), 0
        with urllib.request.urlopen(release.url, timeout=GATEWARE_TIMEOUT) as response, open(part, "wb") as f:
            while chunk := response.read(GATEWARE_CHUNK_SIZE):
                size += len(chunk)
                if size > release.size:
                    raise GatewareError(f"{release.url}: more than the index's {release.size} bytes")
                digest.update(chunk)
                f.write(chunk)

        # Moved into place only when whole and matching.
        if size != release.size or digest.hexdigest() != release.sha256:
            raise GatewareError(f"{release.url}: {size} bytes of SHA-256 {digest.hexdigest()}, "
                                f"not the index's {release.size} bytes of {release.sha256}")
        os.replace(part, directory / release.name)
    finally:
        part.unlink(missing_ok=True)
    style.say("Fetched", f"{release.name}  {style.figure(sys.stderr, f'{size / 1000:.0f}', 'kB')}")


def write_sums(directory, sums, chosen):
    """DIR's SHA256SUMS with a line for each of `chosen` added to `sums`,
    written new and renamed over the old."""
    sums = {**sums, **{r.name: r.sha256 for r in chosen}}
    new = directory / (GATEWARE_SUMS + ".part")
    try:
        new.write_text("".join(f"{digest}  {name}\n" for name, digest in sums.items()))
        os.replace(new, directory / GATEWARE_SUMS)
    finally:
        new.unlink(missing_ok=True)


def download(releases, args, style):
    """Fetches the chosen releases into -o's directory, checked first,
    and writes the directory to standard output."""
    directory = Path(args.output).absolute()
    chosen = choose(releases, args.version, args.boards)
    directory.mkdir(parents=True, exist_ok=True)
    sums = read_sums(directory)
    wanted = check(chosen, directory, sums)
    for release in chosen:
        if release in wanted:
            fetch(release, directory, style)
        else:
            style.say("Kept", f"{release.name}, already in {directory}")
    write_sums(directory, sums, chosen)
    print(directory)


def main():
    """Lists the releases, or fetches a version's; the exit status 0, 1
    on a refusal, 2 on a wrong command line."""
    parser = ArgumentParser(
        description="The gateware's releases at zesdr.org: given no VERSION, a table of them; given VERSION, "
                    "its tarballs, of each BOARD or of every board, fetched into DIR and checked against "
                    "the index's SHA-256, with their lines in DIR's SHA256SUMS.",
        epilog="examples:\n  gateware_release.py\n  gateware_release.py -o release 0.1\n"
               "  gateware_release.py -o release 0.1 antsdr_e200",
        formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("version", nargs="?", metavar="VERSION", help="the release's version, as the table shows it")
    parser.add_argument("boards", nargs="*", metavar="BOARD", help="a board, as the table shows it; every board if none")
    parser.add_argument("-o", "--output", metavar="DIR", help="the release directory, made where missing; "
                                                              "needed with VERSION")
    parser.add_argument("--plain", action="store_true", help="no colour and no escape sequence")
    parser.add_argument("--color", choices=("auto", "always", "never"), default="auto",
                        help="colour on a terminal (auto), always or never")
    args = parser.parse_args()
    if args.version is not None and args.output is None:
        parser.error("give the release directory, -o DIR, with VERSION")
    style = Style(args.plain, args.color)

    try:
        releases = parse_index(fetch_index(GATEWARE_INDEX_URL), GATEWARE_INDEX_URL)
        if args.version is None:
            sys.stdout.write(table(releases, style, sys.stdout))
        else:
            download(releases, args, style)
    except MissingRelease as e:
        style.error(f"{e}; the releases:")
        sys.stderr.write(table(releases, style, sys.stderr))
        return 1
    except GatewareError as e:
        style.error(str(e))
        return 1
    except OSError as e:
        style.error(str(getattr(e, "reason", e)))
        return 1
    except KeyboardInterrupt:
        return GATEWARE_INTERRUPTED
    return 0


if __name__ == "__main__":
    sys.exit(main())
