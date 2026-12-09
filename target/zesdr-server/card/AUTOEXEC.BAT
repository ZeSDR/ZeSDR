#!/bin/sh
#
# AUTOEXEC.BAT: the radio server's loop on the microSD card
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
# Run by the card's watcher (zesdr-launch watch) as the board's user in
# /media/sd, AUTOEXEC_DIR naming it, when the card goes in, in a session
# of its own that the card's removal or eject ends (ARCH-113). It waits for
# the radio's devices, then once a second asks whether the server's
# container runs, and starts it a second after it has found it not
# running: absent, or stopped by itself (a crash, a stop). Every start of
# the server holds the chip in reset first (ARCH-108). A server that has
# ended QUICK_ENDS times in a row within QUICK_RUN seconds of its start is
# started again only after BACKOFF seconds, said on the console, so
# that a server that cannot run does not restart for ever every two
# seconds. A card that holds other software runs its lines in front of
# this loop.

SERVER=zesdr-server
DEVICE=/dev/zesdr/spi          # S25sdr links it last of the radio's devices
POLL=1                         # Seconds between two polls; the wait to a start.
QUICK_RUN=10                   # Seconds: a server that ends sooner ends quickly.
QUICK_ENDS=3                   # Quick ends in a row before the longer wait.
BACKOFF=30                     # Seconds of the longer wait.

# say writes a line on the console, the script's output.
say() {
	echo "AUTOEXEC.BAT: $*"
}

# running tells whether the server's container runs: zesdr-launch list
# prints a line per container, its name and "running" or "stopped".
running() {
	sudo zesdr-launch list | awk -v name="$SERVER" '$1 == name && $2 == "running" { found = 1 } END { exit !found }'
}

# The card's directory, which the watcher names.
if [ ! -d "$AUTOEXEC_DIR/$SERVER" ]; then
	say "no $SERVER directory in '$AUTOEXEC_DIR': the radio server is not started"
	exit 1
fi

# The radio's devices first: the server opens them at its start.
if [ ! -e "$DEVICE" ]; then
	say "waiting for $DEVICE, the radio's devices"
	while [ ! -e "$DEVICE" ]; do
		sleep "$POLL"
	done
fi

# The loop: a server that does not run is started a second later, or
# BACKOFF seconds later after QUICK_ENDS quick ends in a row.
started=0
quick=0
while :; do
	if ! running; then
		if [ "$started" -ne 0 ] && [ $(($(date +%s) - started)) -lt "$QUICK_RUN" ]; then
			quick=$((quick + 1))
		else
			quick=0
		fi
		if [ "$quick" -ge "$QUICK_ENDS" ]; then
			say "$SERVER ended $quick times within ${QUICK_RUN} s of its start: next start in ${BACKOFF} s"
			sleep "$BACKOFF"
			quick=0
		else
			sleep "$POLL"
		fi
		sudo zesdr-launch start "$AUTOEXEC_DIR/$SERVER"
		started=$(date +%s)
	fi
	sleep "$POLL"
done
