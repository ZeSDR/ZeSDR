#
# rxtx.py: receive and transmit: rx, tx, enable, status, info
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
# The commands of the server's domain rxtx: `rx` and `tx`, a setting read
# (rx_get, tx_get, a watcher's) or set (rx_set, tx_set, the holder's): the LO,
# the rate and the bandwidth in Hz, the gain in dB, both channels or one (`rx
# gain DB [CHANNEL]`); `enable`, which directions are on, read or switched;
# `status`, the chip's state, a read; `info`, its identity and the features the
# board's gateware has, the holder's (ARCH-102); `ensm alert|fdd`, the state
# machine forced, answered as status; `reg read ADDRESS [COUNT]` and `reg write
# ADDRESS VALUE`, the chip's registers, a read a watcher's.

from zesdr_client.words import (RADIO_CHANNELS, RADIO_ENABLE, RADIO_RX_GAIN, RADIO_SETTINGS, RADIO_TX_GAIN,
                                REQUEST_FIELD_MAX)
from zesdr_client.zesdr_constants import ZESDR_RADIO_LO_MAX, ZESDR_RADIO_LO_MIN

from ..grammar import Choice, Form, Frequency, Gain, Literal, Number, Optional, command

RXTX_ENSM = {"alert": "ENSM_TARGET_ALERT", "fdd": "ENSM_TARGET_FDD"}   # ensm's states.
RXTX_REG_LAST = 0x3FF                          # The chip's last register.
RXTX_REG_COUNT = 256                           # Registers a read at most.
RXTX_REG_VALUE = 0xFF                          # A register's largest value: 8 bits.
RXTX_REG_ADDRESS = Number("address", "ADDRESS", 0, RXTX_REG_LAST)


def settings(*words):
    """The settings of `words`, each with its enumeration's name."""
    return {word: RADIO_SETTINGS[word] for word in words}


def read_fields(values):
    """reg read's fields: the address and the count, checked not to pass
    the last register; ValueError naming COUNT otherwise."""
    last = values["address"] + values.get("count", 1) - 1
    if last > RXTX_REG_LAST:
        raise ValueError(f"COUNT: {values['count']} from {values['address']:#05x} passes the last register, "
                         f"{RXTX_REG_LAST:#05x}")
    return values


def radio_forms(path, *gain):
    """The forms of `path` (rx or tx), its gain the words `gain`: a
    setting read, the LO, the rate or the bandwidth set in Hz, the gain
    in dB."""
    return (Form(f"{path}_get", Choice("setting", RADIO_SETTINGS)),
            Form(f"{path}_set", Choice("setting", settings("lo")), Frequency("hz", "HZ", ZESDR_RADIO_LO_MIN, ZESDR_RADIO_LO_MAX)),
            Form(f"{path}_set", Choice("setting", settings("rate", "bandwidth")),
                 Frequency("hz", "HZ", 1, REQUEST_FIELD_MAX)),
            Form(f"{path}_set", Choice("setting", settings("gain")), *gain))


# A gain of one channel or both, each way (REQ-RAD-002).
RXTX_CHANNEL = Optional(Number("channel", "CHANNEL", min(RADIO_CHANNELS), max(RADIO_CHANNELS)))
command(*radio_forms("rx", Gain("gain_mdb", "DB", *RADIO_RX_GAIN), RXTX_CHANNEL))
command(*radio_forms("tx", Gain("gain_mdb", "DB", *RADIO_TX_GAIN), RXTX_CHANNEL))
command(Form("enable_get"), Form("enable_set", Choice("word", RADIO_ENABLE)))
command(Form("status"))
command(Form("info"))
command(Form("ensm", Choice("state", RXTX_ENSM)))
command(Form("reg_read", Literal("read"), RXTX_REG_ADDRESS, Optional(Number("count", "COUNT", 1, RXTX_REG_COUNT)),
             build=read_fields),
        Form("reg_write", Literal("write"), RXTX_REG_ADDRESS, Number("value", "VALUE", 0, RXTX_REG_VALUE)))
