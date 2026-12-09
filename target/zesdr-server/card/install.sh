#!/bin/sh
#
# install.sh: the radio server's card directory put on the board's card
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
# Run on the board as the board's user over SSH, by make
# zesdr-server-install, in the directory where it copied the card's
# directory (make zesdr-server-card: AUTOEXEC.BAT, zesdr-server/), which it
# removes; each step said on standard error. The card is read-only, and
# every write of the install's is within a window (sudo zesdr-launch write,
# ARCH-134), which makes it writable for the write's moment; an image without
# the window, found by an empty one first, is refused before anything is
# written. The build's files are written under a new name in one window while
# the old server runs; in a second, the server is stopped when the card holds
# its container, running or not, and the files are renamed over the old once
# no loop device holds the old root, as no window replaces a root that one
# holds; a start waits while a window is open (ARCH-134). config.json is the
# board's one place of the server's variables (ARCH-101): one the card holds
# that differs from the build's is replaced only when asked
# (--replace-config), and the install is refused otherwise, before anything
# changes. An AUTOEXEC.BAT the card
# lacks is written; one that is not the server's loop is kept, saying so,
# unless asked to replace it (--replace-autoexec). The server's state is left
# as it is, but what a server that kept its keys on the card left there: its
# certificate, the certificate's key, the signing key and the clock's floor are
# removed with every file of signers/, in the window of the rename, and said
# (ARCH-113): every token is revoked, and
# every client pins the board again. A card without them keeps its signers, so
# that the install can run again. The card's loop starts the new server
# (ARCH-113): the watcher is asked to run the card's AUTOEXEC.BAT when none of
# it runs (zesdr-launch autoexec), as it runs it only as the card goes in. On
# an image without that command (its usage, exit status 2), or when the watcher
# runs none, the install starts the server itself unless the script runs, and
# says which it did. A card's own AUTOEXEC.BAT that the install keeps gets
# neither: it decides whether the server starts, which the install says
# (ARCH-113). The card is read-only on every way out, a signal's among them,
# with no file left under a new name.

set -e

CARD=/media/sd
SERVER=zesdr-server
NEW=card                                       # What make copied, here.
SCRIPT=/run/autoexec/AUTOEXEC.BAT              # The watcher's copy of the card's script.
USAGE=2                                        # zesdr-launch's exit status for its usage.
# What a server that kept its keys on the card left there, which the
# server now keeps in the board's store or in memory (ARCH-135).
OLD_STATE="certificate.pem certificate-key.pem signing-key clock-floor"
SIGNERS=signers                                # Every signer's file, removed with them.
LOOP_WAIT=5                                    # Seconds a stopped root's loop device is given.
SAID="zesdr-server-install: "                  # The head of each line the install says.

# say writes a line of the install's on standard error.
say() {
	echo "$SAID$*" >&2
}

# refuse ends the install, saying why.
refuse() {
	say "$*"
	exit 1
}

# script_runs tells whether the card's script runs: a sh whose one
# argument is the watcher's copy, in BusyBox's ps -o args, which puts a
# process's name in braces in front of its arguments where the two differ.
# A ps that lists nothing ends the install, as no answer could be trusted.
script_runs() {
	processes=$(ps -o args) && [ "$(echo "$processes" | head -n 1)" = COMMAND ] ||
		refuse "no process list from ps: start $SERVER if it does not run (sudo zesdr-launch start $CARD/$SERVER)"
	echo "$processes" | awk -v script="$SCRIPT" '{ i = ($1 ~ /^\{.*\}$/) ? 2 : 1 } NF == i + 1 && $i ~ /(^|\/)sh$/ && $(i + 1) == script { found = 1 } END { exit !found }'
}

# window runs a command within a window of the card's (ARCH-134), which
# makes the card writable, runs it, syncs and makes the card read-only
# again, also when the command fails.
window() {
	sudo zesdr-launch write -- "$@"
}

# has_window tells whether the board's zesdr-launch has the window, by an
# empty one: true cannot end with the usage's status, so a window's
# command that does is never taken for an image without one.
has_window() {
	sudo zesdr-launch write -- true && return
	status=$?
	[ "$status" -ne "$USAGE" ] || return 1
	refuse "the card's window does not open (zesdr-launch write): nothing has been written"
}

# restore removes, within a window, the files staged and not renamed: the
# card as it was before the install, or as the stop left it.
restore() {
	[ -n "$staged" ] || return 0
	set -- $staged
	staged=
	window sh -c 'for file; do rm -f "$file.new"; done' sh "$@"
}

# stage copies files of the build's to the card under new names, within
# one window, to be renamed over the old by swap; its arguments are pairs
# of the build's file and the card's.
stage() {
	for card in $(printf '%s\n' "$@" | sed -n 'n;p'); do staged="$staged $card"; done
	window sh -c 'mkdir -p "$0" && while [ $# -gt 0 ]; do cp "$1" "$2.new" || exit; shift 2; done' \
		"$CARD/$SERVER" "$@"
}

# old_state tells whether the card holds what a server that kept its keys
# on the card left there: one of OLD_STATE in the server's directory.
old_state() {
	for file in $OLD_STATE; do
		[ ! -e "$CARD/$SERVER/$file" ] || return 0
	done
	return 1
}

# swap stops the server when the card holds its container, running or not,
# waits until no loop device holds its old root, and renames the staged
# files over the old, each at once, within one window: no window replaces
# a root that a loop device holds (ARCH-134). With retire yes, the old
# server's state and signers/ are removed in the same window (ARCH-113):
# every token is revoked, the operator's signers' too, and the new server
# makes its certificate in the store.
swap() {
	set -- "$SERVER" "$CARD/$SERVER" "$retire" "$OLD_STATE" "$SIGNERS" "$LOOP_WAIT" "$SAID" $staged
	window sh -c 'server=$1 dir=$2 retire=$3 old=$4 signers=$5 wait=$6 said=$7; shift 7
		list=$(zesdr-launch list) || exit
		if printf "%s\n" "$list" | grep -q "^$server "; then
			stop=$(zesdr-launch stop "$server" 2>&1) || { status=$?; echo "$stop" >&2; exit $status; }
			echo "$said$server stopped" >&2
		fi
		while grep -qsxF "$dir/rootfs.sqfs" /sys/block/loop*/loop/backing_file; do
			[ "$wait" -gt 0 ] || { echo "$said$dir/rootfs.sqfs is still held by a loop device" >&2; exit 1; }
			wait=$((wait - 1)); sleep 1
		done
		for file; do mv -f "$file.new" "$file" || exit; done
		[ "$retire" = yes ] || exit 0
		cd "$dir" && rm -f $old && rm -rf "$signers"' sh "$@"
	staged=
}

# What is asked.
replace_config=no
replace_autoexec=no
for arg in "$@"; do
	case "$arg" in
	--replace-config) replace_config=yes ;;
	--replace-autoexec) replace_autoexec=yes ;;
	*) refuse "unknown argument '$arg' (--replace-config, --replace-autoexec)" ;;
	esac
done

# A card in the slot, the build's directory here, and the card's files
# against the build's, before anything changes.
[ -f "$NEW/$SERVER/rootfs.sqfs" ] || refuse "no $NEW/$SERVER/rootfs.sqfs here: make zesdr-server-install copies it"
mountpoint -q "$CARD" || refuse "no card in the board's slot"
if [ -e "$CARD/$SERVER/config.json" ] && ! cmp -s "$NEW/$SERVER/config.json" "$CARD/$SERVER/config.json" &&
	[ "$replace_config" = no ]; then
	refuse "the card's $SERVER/config.json differs from the build's: carry its settings into" \
		"target/zesdr-server/card/config.json, or replace it (make zesdr-server-install REPLACE=config)"
fi
autoexec=write
if [ -e "$CARD/AUTOEXEC.BAT" ]; then
	if cmp -s "$NEW/AUTOEXEC.BAT" "$CARD/AUTOEXEC.BAT"; then
		autoexec=same
	elif [ "$replace_autoexec" = no ]; then
		autoexec=keep
	fi
fi
retire=no
if old_state; then retire=yes; fi
has_window || refuse "the board's image has no window for the card (zesdr-launch write): update it first"

# The build's files staged within a window while the old server runs;
# the card as it was again on every way out.
config=same
cmp -s "$NEW/$SERVER/config.json" "$CARD/$SERVER/config.json" || config=write
set -- "$NEW/$SERVER/rootfs.sqfs" "$CARD/$SERVER/rootfs.sqfs"
[ "$config" = same ] || set -- "$@" "$NEW/$SERVER/config.json" "$CARD/$SERVER/config.json"
[ "$autoexec" != write ] || set -- "$@" "$NEW/AUTOEXEC.BAT" "$CARD/AUTOEXEC.BAT"
staged=
trap restore EXIT
trap 'exit 1' HUP INT TERM PIPE
stage "$@"

# The server stopped, which unmounts its root, and the files renamed over
# the old, within one window (ARCH-134).
swap
say "$SERVER/rootfs.sqfs replaced"
if [ "$retire" = yes ]; then
	say "the old server's state removed from the card ($OLD_STATE, $SIGNERS/):" \
		"every token is revoked, mint them again (sudo zesdr-credential token mint --expires D);" \
		"the board's certificate is made anew, so every client pins the board again" \
		"(sudo zesdr-credential fingerprint)"
fi
case "$config" in
write) say "$SERVER/config.json written" ;;
same) say "$SERVER/config.json is the build's already" ;;
esac
case "$autoexec" in
write)
	say "AUTOEXEC.BAT written: the server's loop" ;;
same)
	say "AUTOEXEC.BAT is the server's loop already" ;;
keep)
	say "AUTOEXEC.BAT kept: it is not the server's loop, which must run for the server to start;" \
		"add the loop's lines (target/zesdr-server/card/AUTOEXEC.BAT) or replace it" \
		"(make zesdr-server-install REPLACE=autoexec)" ;;
esac
rm -r "$NEW"

# The card's own script kept decides the rest; the server's loop is asked
# to run when none of it runs, which starts the new one (ARCH-113).
if [ "$autoexec" = keep ]; then
	say "the new $SERVER is in place: the card's own AUTOEXEC.BAT starts it, or not"
	exit 0
fi
answer=$(sudo zesdr-launch autoexec 2>&1) && status=0 || status=$?
if [ "$status" -eq 0 ]; then
	say "${answer#zesdr-launch: }: it starts $SERVER"
	exit 0
fi
[ "$status" -eq "$USAGE" ] || say "${answer#zesdr-launch: }"

# An image without autoexec, or a script the watcher runs none of: the
# server started here unless the script runs.
if script_runs; then
	say "the card's AUTOEXEC.BAT runs: it starts $SERVER"
else
	sudo zesdr-launch start "$CARD/$SERVER"
	say "no AUTOEXEC.BAT runs: $SERVER started by the install"
fi
