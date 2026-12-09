#
# words.py: the radio's words and limits, shared by the command line and
# the radio by name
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
# One place for what the command line's grammar (zesdr_cli/commands) and
# the radio by name (radio.py, bandplan.py) both write: the words of the
# requests' enumerations, and the limits a value is checked against before
# it is sent (written once, also across tools). Plain
# Python, no NumPy: the command line imports it.
#
# The spectrum datagram's numbers (its widths, its largest count and
# shift, its 16-bit fields), the IQ packet's (its channels) and the
# downmixers' packet's (their count and decimations) are read
# from the formats' descriptions (FMT-001), with the format's reader,
# which needs no NumPy; the gateware's package that holds them is the
# gateware release's python/bitqan, which the environment puts on the
# import path.

from bitqan.common.format_reader import reader
from bitqan.downmix.format import DMX
from bitqan.iqstream.format import IQ
from bitqan.spectrum_engine.format import SPECTRUM

REQUEST_FIELD_MAX = 2**32 - 1                  # A request's 32-bit count: samples, words, Hz of a rate.
NET_IP_UDP_SIZE = 28                           # Bytes of IPv4's and UDP's headers, which an SDR MTU counts.

RADIO_MDB = 1000                               # Thousandths of a dB in a dB: a gain on the wire.
RADIO_MODES = {"2r2t": "MODE_2R2T", "1r1t": "MODE_1R1T"}    # init's modes by their words.
RADIO_CHANNELS = (1, 2)                        # A channel of 1R1T: RX1 or RX2, TX1 or TX2.
RADIO_SETTINGS = {"lo": "SETTING_LO", "rate": "SETTING_RATE", "bandwidth": "SETTING_BANDWIDTH",
                  "gain": "SETTING_GAIN"}      # rx's and tx's settings by their words.
RADIO_ENABLE = {"rx": "ENABLE_WORD_RX", "tx": "ENABLE_WORD_TX", "both": "ENABLE_WORD_BOTH",
                "off": "ENABLE_WORD_OFF", "reset": "ENABLE_WORD_RESET"}   # enable's words.
RADIO_RX_GAIN = (-100, 100)                    # Receive in whole dB here; the chip's range at the LO the driver's.
RADIO_TX_GAIN = (-89.75, 0, 0.25)              # Transmit: 0 to -89.75 dB in quarters.
RADIO_TONE_TARGETS = {"tx": "TONE_TARGET_TX", "rx": "TONE_TARGET_RX"}   # tone's paths by their words.
RADIO_TONE_FRACTIONS = (1, 4)                  # The tone's frequency in 32nds of the sample rate.
RADIO_TONE_LEVELS = (0, 6, 12, 18)             # The tone's level, dB below full scale.

SPECTRUM_FORMAT = reader(SPECTRUM)             # The spectrum datagram's description, read.
SPECTRUM_WIDTHS = {str(width): width for width in vars(SPECTRUM_FORMAT.values.width).values()}
SPECTRUM_WIDTH_FULL = SPECTRUM_FORMAT.values.width.bits16      # A bin's whole value.
SPECTRUM_DATAGRAM_HEADER = SPECTRUM_FORMAT.header.size              # Bytes of a datagram's header.
SPECTRUM_BLOCKS_MAX = SPECTRUM_FORMAT.constants["block_count_max"]
SPECTRUM_LINEAR_SHIFT_MAX = SPECTRUM_FORMAT.constants["shift_max"]
# The largest first bin and block size: their fields' width.
SPECTRUM_BINS_MAX = 2**next(p.field.bits for p in SPECTRUM_FORMAT.header.places if p.field.name == "block_size") - 1

IQ_FORMAT = reader(IQ)                         # The IQ packet's description, read.
IQ_SET_CHANNELS_MAX = IQ_FORMAT.constants["channels_max"]         # Channels a set can have.
IQ_MASK_MAX = 2**IQ_SET_CHANNELS_MAX - 1           # A channel mask: a bit per channel, 3.
# Sets a packet at most: its field's width.
IQ_SETS_MAX = 2**next(p.field.bits for p in IQ_FORMAT.header.places if p.field.name == "sets") - 1

DMX_FORMAT = reader(DMX)                       # The downmixers' packet's description, read.
DMX_MIXERS = DMX_FORMAT.constants["downmixers"]          # The downmixers, 0 to 3.
# Their decimations, 2^code from code_min to a frame's: 4, 8, 16 and 32.
DMX_DECIMATIONS = tuple(2**c for c in range(DMX_FORMAT.constants["code_min"],
                                            DMX_FORMAT.constants["frame_instants"].bit_length()))
DMX_CHANNELS = {"rx1": "CHANNEL_RX1", "rx2": "CHANNEL_RX2"}  # A downmixer's channel by its word.
