#
# selftest.py: the chip's test signals: loopback and tone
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
#
# The commands of the server's domain selftest: `loopback on|off`, the chip's
# digital loopback; `tone tx|rx FRACTION LEVEL [CHANNELS]`, the chip's test
# tone into its transmit or its receive path; `tone off`; and `loopdelay
# RXGAIN TXGAIN [FREQ | sweep [STEP]] [internal] [packets N] [duration_ms D]`,
# the delay from TX to RX through the data port (ARCH-142), a long request
# whose tests the session writes as log lines. All are the holder's; loopback
# and tone need `init`, loopdelay sets the chip up itself. loopdelay's forms
# all take both gains. The words and ranges shared with the radio by name are
# zesdr_client.words'.

from zesdr_client.words import (IQ_MASK_MAX, RADIO_RX_GAIN, RADIO_TONE_FRACTIONS, RADIO_TONE_LEVELS,
                                RADIO_TONE_TARGETS, RADIO_TX_GAIN)
from zesdr_client.zesdr_constants import ZESDR_RADIO_LO_MAX, ZESDR_RADIO_LO_MIN

from ..grammar import GRAMMAR_ON_OFF, Choice, Form, Frequency, Gain, Literal, Number, Optional, command

SELFTEST_LEVELS = {str(level): level for level in RADIO_TONE_LEVELS}     # LEVEL's words.
SELFTEST_STEP_MIN = 1_000_000                  # loopdelay's sweep step at least, in Hz.
SELFTEST_PACKETS = (1, 1_000_000)              # loopdelay's replies a test sums.
SELFTEST_DURATION_MS = (1, 60_000)             # loopdelay's time bound of a test, in ms.

# loopdelay's words: the two gains in front, the path, the packets and the
# time bound after the carriers; its forms, in order, one carrier, a sweep
# with its step, one without it, and a sweep without its word.
LOOPDELAY_GAINS = (Gain("rx_gain_mdb", "RXGAIN", *RADIO_RX_GAIN), Gain("tx_gain_mdb", "TXGAIN", *RADIO_TX_GAIN))
LOOPDELAY_AFTER = (Optional(Choice("internal", {"internal": True})),
                   Optional(Literal("packets"), Number("packets", "N", *SELFTEST_PACKETS)),
                   Optional(Literal("duration_ms"), Number("duration_ms", "D", *SELFTEST_DURATION_MS)))

command(Form("loopback", Choice("on", GRAMMAR_ON_OFF)))
command(Form("tone", Choice("target", RADIO_TONE_TARGETS), Number("fraction", "FRACTION", *RADIO_TONE_FRACTIONS),
             Choice("level_db", SELFTEST_LEVELS, "LEVEL"), Optional(Number("channels", "CHANNELS", 1, IQ_MASK_MAX))),
        Form("tone_off", Literal("off")))
command(Form("loopdelay", *LOOPDELAY_GAINS, Frequency("hz", "FREQ", ZESDR_RADIO_LO_MIN, ZESDR_RADIO_LO_MAX),
             *LOOPDELAY_AFTER),
        Form("loopdelay", *LOOPDELAY_GAINS, Literal("sweep"),
             Frequency("step_hz", "STEP", SELFTEST_STEP_MIN, ZESDR_RADIO_LO_MAX), *LOOPDELAY_AFTER),
        Form("loopdelay", *LOOPDELAY_GAINS, Literal("sweep"), *LOOPDELAY_AFTER),
        Form("loopdelay", *LOOPDELAY_GAINS, *LOOPDELAY_AFTER))
