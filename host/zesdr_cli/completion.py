#
# completion.py: completion from the grammar, in a session and in the shell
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
# Completion (REQ-HOST-005): in a session, readline's completer; in the shell,
# the script `zesdr completion bash` prints, which asks zesdr itself for the
# words (zesdr completion words LINE), so that both complete from the one
# grammar (grammar.complete) and the options' one declaration.

import sys

from . import grammar, options

# The shell's script: the line up to the cursor handed to zesdr, its
# words one a line back; a directory's name keeps the cursor behind its /.
COMPLETION_BASH = r"""# zesdr's completion in bash, printed by `zesdr completion bash`:
#     source <(zesdr completion bash)
_zesdr() {
    local IFS=$'\n'
    COMPREPLY=($(zesdr completion words "${COMP_LINE:0:COMP_POINT}" 2>/dev/null))
    if [[ ${#COMPREPLY[@]} -eq 1 && ${COMPREPLY[0]} == */ ]]; then
        compopt -o nospace
    fi
}
complete -F _zesdr zesdr
"""
COMPLETION_SHELLS = {"bash": COMPLETION_BASH}
COMPLETION_WORDS = "words"                     # The script's call back into zesdr.


class Completer:
    """readline's completer in a session: the grammar's words for the
    one under the cursor, after the line's words before it."""

    def __init__(self, readline):
        """Takes the readline module."""
        self.readline, self.found = readline, []

    def __call__(self, text, state):
        """The `state`th completion of `text`; None after the last."""
        if state == 0:
            before = self.readline.get_line_buffer()[:self.readline.get_begidx()]
            self.found = grammar.complete(before.split(), text)
        return self.found[state] if state < len(self.found) else None


def shell_words(line):
    """The completions of the word under the cursor at the end of the
    shell's `line` (from zesdr on): the options and their values, then
    `completion`'s words or the command's from the grammar."""
    # The line's words after zesdr, the last the one being completed.
    words = line.split()[1:] + ([""] if not line or line[-1].isspace() else [])
    if not words:
        return []
    *before, prefix = words

    # The options, skipped with their values; the value of the one before
    # the cursor, or after its =.
    i = 0
    while i < len(before) and before[i].startswith("-"):
        flag, equals, _ = before[i].partition("=")
        i += 2 if options.takes_value(flag) and not equals else 1
    if i > len(before):
        return option_values(options.takes_value(before[-1]), prefix)
    command = before[i:]
    if not command and prefix.startswith("-"):
        flag, equals, value = prefix.partition("=")
        if equals:
            return option_values(options.takes_value(flag), value)
        return [f for f in options.flags() if f.startswith(prefix)]

    # The command line's own word, then the grammar's.
    if command[:1] == ["completion"]:
        return [w for w in COMPLETION_SHELLS if w.startswith(prefix)] if len(command) == 1 else []
    found = grammar.complete(command, prefix)
    return found + (["completion"] if not command and "completion".startswith(prefix) else [])


def option_values(settings, prefix):
    """The values of an option with `settings` that begin with `prefix`:
    its choices, or files for a FILE."""
    if settings is None:
        return []
    if settings.get("choices"):
        return [c for c in settings["choices"] if c.startswith(prefix)]
    return grammar.File(None, "FILE").candidates(prefix) if settings.get("metavar") == "FILE" else []


def main(words, output):
    """zesdr completion SHELL, the shell's script; zesdr completion words
    LINE, the script's call. Its exit status: 2 for words it does not
    take."""
    if len(words) == 1 and words[0] in COMPLETION_SHELLS:
        output.write(sys.stdout, COMPLETION_SHELLS[words[0]])
        return 0
    if len(words) == 2 and words[0] == COMPLETION_WORDS:
        output.write(sys.stdout, "".join(f"{w}\n" for w in shell_words(words[1])))
        return 0
    output.error(f"completion takes {'|'.join(COMPLETION_SHELLS)}")
    return 2
