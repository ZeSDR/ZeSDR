#
# manpage.py: the help pages: read, checked and shown man-page style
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
# The help pages, one per command, beside the protocol's description
# in target/zesdr-server/api/help/<command>.md: read, checked against the
# template's sections and its reduced Markdown, and shown man-page style
# by this code, with no Markdown library (ARCH-096): the sections'
# headings bold at the left margin, the body indented, code and examples
# in a colour of their own and indented further, paragraphs wrapped to the
# terminal's width, through a pager when longer than the screen. Without
# colour the same layout in plain text; off a terminal, or with --plain,
# no pager either.
#
#     sections = parse(text)       [(heading, [block, ...]), ...]; a block
#                                  is ("paragraph", text), ("list", [items])
#                                  or ("code", [lines])
#     lines = render(sections, width, colour)

import os
import re
import shlex
import shutil
import signal
import subprocess
import sys
from pathlib import Path

from zesdr_client.report import REPORT_BOLD, REPORT_CYAN, REPORT_RESET, REPORT_UNDERLINE

MANPAGE_DIR = Path(__file__).resolve().parents[2] / "target/zesdr-server/api/help"
# The template's sections, in their order, each once.
MANPAGE_SECTIONS = ("NAME", "SYNOPSIS", "DESCRIPTION", "ARGUMENTS", "EXAMPLES", "SEE ALSO")
MANPAGE_FENCE = "```"
MANPAGE_INDENT = 7                             # The body's, as man indents it.
MANPAGE_CODE_INDENT = 11                       # Code and examples, further in.
MANPAGE_LIST_INDENT = 2                        # A list item's text behind its dash.
MANPAGE_WIDTH = 80                             # Off a terminal.
MANPAGE_PAGER = "less -R"                      # Without $PAGER.
# less's options where LESS gives none, as git sets them: colours shown,
# no screen cleared, ended at once by a page that fits.
MANPAGE_LESS = "FRX"
# The inline Markdown taken: `code`, **bold**, *italic*.
MANPAGE_INLINE = re.compile(r"`([^`]+)`|\*\*([^*]+)\*\*|\*([^*]+)\*")
# What the reduced Markdown does not take, outside code: a link or an
# image, HTML, a table's row, emphasis by underscores, a quote, a
# numbered list, a setext heading's underline.
MANPAGE_REFUSED = (
    (re.compile(r"\]\(|!\["), "a link or an image"),
    (re.compile(r"<[A-Za-z/!]"), "HTML"),
    (re.compile(r"^\s*\|"), "a table"),
    (re.compile(r"(?<![\w`])_[^_\s][^_]*_(?![\w`])"), "emphasis by underscores"),
    (re.compile(r"^\s*>"), "a quote"),
    (re.compile(r"^\s*\d+[.)]\s"), "a numbered list"),
    (re.compile(r"^\s*(=+|-{2,})\s*$"), "a heading's underline"),
)


class PageError(ValueError):
    """A help page outside the template or its Markdown: the reason and
    the line's number."""


def path_of(name):
    """The help page of the command `name`."""
    return MANPAGE_DIR / f"{name}.md"


def parse(text):
    """The sections of a help page's `text`: (heading, blocks) in order.
    PageError for a section missing, added, repeated or out of its order,
    and for Markdown other than the template's."""
    sections, blocks, code, paragraph, items = [], None, None, [], None

    def close():
        """Ends the paragraph or list under way."""
        nonlocal paragraph, items
        if paragraph:
            blocks.append(("paragraph", " ".join(paragraph)))
        if items:
            blocks.append(("list", items))
        paragraph, items = [], None

    for number, line in enumerate(text.splitlines(), 1):
        # A fenced block: taken as it is, up to its closing fence.
        if code is not None:
            if line == MANPAGE_FENCE:
                blocks.append(("code", code))
                code = None
            else:
                code.append(line)
            continue
        if line.startswith(MANPAGE_FENCE):
            if line != MANPAGE_FENCE:
                raise PageError(f"line {number}: a fenced block names no language")
            close()
            code = []
            continue

        # A heading: # NAME first, then the template's ## sections.
        heading = re.fullmatch(r"(#+) (.+)", line)
        if heading:
            close()
            level = 1 if not sections else 2
            if len(heading[1]) != level:
                raise PageError(f"line {number}: a heading of level {len(heading[1])}, not {level}")
            blocks = []
            sections.append((heading[2], blocks))
            continue
        if line.startswith("#") or blocks is None:
            raise PageError(f"line {number}: the page begins with # NAME, then ## sections")

        # Prose: refused where it holds what the reduced Markdown lacks.
        check(line, number)
        if not line.strip():
            close()
        elif line.startswith("- "):
            if paragraph:
                close()
            items = (items or []) + [line[2:].strip()]
        elif items and line.startswith(" " * MANPAGE_LIST_INDENT) and not line.lstrip().startswith("- "):
            items[-1] += " " + line.strip()
        elif line.startswith(" "):
            raise PageError(f"line {number}: indented text outside a list item, or a nested list")
        else:
            paragraph.append(line.strip())
    if code is not None:
        raise PageError("a fenced block is not closed")
    close()

    # The template's sections, in order, each once; NAME one line,
    # `command - what it does`.
    names = tuple(name for name, _ in sections)
    if names != MANPAGE_SECTIONS:
        raise PageError(f"the sections are {', '.join(names)}, not {', '.join(MANPAGE_SECTIONS)}")
    name = sections[0][1]
    if len(name) != 1 or name[0][0] != "paragraph" or " - " not in name[0][1]:
        raise PageError("NAME is one line: the command - what it does")
    return sections


def check(line, number):
    """PageError when the prose `line` (its inline code aside) holds
    Markdown the template does not take, or emphasis left open."""
    prose = re.sub(r"`[^`]*`", "", line)
    for pattern, what in MANPAGE_REFUSED:
        if pattern.search(prose):
            raise PageError(f"line {number}: {what}")
    if prose.count("`") or MANPAGE_INLINE.sub("", line).count("*"):
        raise PageError(f"line {number}: inline code or emphasis left open")


def render(sections, width, colour):
    """The lines of a page's `sections`, man-page style, `width` columns
    wide, in colour or not."""
    def paint(text, style):
        """`text` in `style` when in colour."""
        return f"{style}{text}{REPORT_RESET}" if colour else text

    lines = []
    for heading, blocks in sections:
        lines.append(paint(heading, REPORT_BOLD))
        for kind, content in blocks:
            if kind == "code":
                lines += [" " * MANPAGE_CODE_INDENT + paint(line, REPORT_CYAN) if line else "" for line in content]
            elif kind == "paragraph":
                lines += wrap(inline(content, paint), MANPAGE_INDENT, MANPAGE_INDENT, width)
            else:
                for item in content:
                    lines += wrap(inline(item, paint), MANPAGE_INDENT, MANPAGE_INDENT + MANPAGE_LIST_INDENT, width,
                                  "-" + " " * (MANPAGE_LIST_INDENT - 1))
            lines.append("")
    return lines[:-1] if lines and not lines[-1] else lines


def inline(text, paint):
    """The words of a paragraph's `text`, each as (shown, its visible
    length), its inline code, bold and italic painted and their marks
    left out."""
    # The text in pieces, each with its style.
    pieces, at = [], 0
    for found in MANPAGE_INLINE.finditer(text):
        pieces.append((text[at:found.start()], None))
        code, bold, italic = found.groups()
        pieces.append((code or bold or italic, REPORT_CYAN if code else REPORT_BOLD if bold else REPORT_UNDERLINE))
        at = found.end()
    pieces.append((text[at:], None))

    # The words, a word made of the pieces between two spaces.
    words, shown, length = [], "", 0
    for piece, style in pieces:
        for i, part in enumerate(re.split(r"( +)", piece)):
            if i % 2:
                if length:
                    words.append((shown, length))
                shown, length = "", 0
            elif part:
                shown += paint(part, style) if style else part
                length += len(part)
    if length:
        words.append((shown, length))
    return words


def wrap(words, first, rest, width, bullet=""):
    """`words` wrapped to `width`: the first line indented by `first`
    with `bullet` in front, the others by `rest`."""
    lines, line, used = [], " " * first + bullet, first + len(bullet)
    start = used
    for shown, length in words:
        if used > start and used + 1 + length > width:
            lines.append(line)
            line, used = " " * rest, rest
            start = used
        if used > start:
            line, used = line + " ", used + 1
        line, used = line + shown, used + length
    lines.append(line)
    return lines


def sections(name):
    """The raw Markdown of the help page of the command `name`, by
    section, in order: the heading to its text, blank lines at its ends
    left out. PageError for a page outside the template."""
    text = path_of(name).read_text()
    parse(text)
    parts = re.split(r"^#+ (.+)$", text, flags=re.M)
    return {heading: body.strip("\n") for heading, body in zip(parts[1::2], parts[2::2])}


def fields(name):
    """The help page of the command `name` as a reply's fields, each
    section's name in lower case, its spaces underscores, to its raw
    Markdown (help off a terminal or with --json)."""
    return {heading.lower().replace(" ", "_"): text for heading, text in sections(name).items()}


def name_line(name):
    """The NAME line of the command `name`'s page: (the command, what it
    does)."""
    sections = parse(path_of(name).read_text())
    command, _, what = sections[0][1][0][1].partition(" - ")
    return command, what


def show(name, output):
    """Shows the help page of the command `name` on standard output, man-
    page style; through the pager on a terminal when it is longer than
    the screen. OSError for a page that cannot be read, PageError for
    one outside the template."""
    sections = parse(path_of(name).read_text())
    page(render(sections, width(), output.colour[sys.stdout]), output)


def width():
    """The width the page is wrapped to: the terminal's, else
    MANPAGE_WIDTH."""
    return shutil.get_terminal_size((MANPAGE_WIDTH, 0)).columns if sys.stdout.isatty() else MANPAGE_WIDTH


def page(lines, output):
    """Writes `lines` to standard output: through $PAGER (else less -R,
    LESS=FRX where LESS is not set) on a terminal, without --plain, when
    they are more than the screen holds, a Ctrl-C left to the pager;
    directly otherwise, or when the pager cannot be started."""
    text = "".join(f"{line}\n" for line in lines)
    if sys.stdout.isatty() and not output.plain and len(lines) >= shutil.get_terminal_size().lines:
        try:
            pager = subprocess.Popen(shlex.split(os.environ.get("PAGER") or MANPAGE_PAGER), stdin=subprocess.PIPE,
                                     text=True, env={"LESS": MANPAGE_LESS, **os.environ})
        except OSError:
            pager = None                        # No such pager: written directly.
        if pager is not None:
            # Ctrl-C is the pager's while it runs (less aborts a search by
            # it), as git and man leave it; the page counts as shown.
            previous = signal.signal(signal.SIGINT, signal.SIG_IGN)
            try:
                pager.communicate(text)
            except BrokenPipeError:
                pager.wait()                    # The pager quit before it read all.
            finally:
                signal.signal(signal.SIGINT, previous)
            return
    output.write(sys.stdout, text)
