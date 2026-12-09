#
# port.py: the data port's and the chip's life: reset, init, tune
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
# The commands of the server's domain port: `reset`, the chip back to its
# power-up state; `init` and `init 1r1t RX TX`, the chip set up in full, in
# 2R2T or in 1R1T with one channel each way (ARCH-079); `tune [WORDS]`, the
# data port's delays tuned; `eye [WORDS]`, the gateware's receive delay swept;
# `port`, the port's state and 16 samples; `prbs rx|loopback [WORDS]`, `prbs
# tx`, `prbs status` and `prbs stop`, the port's tests. All are the holder's
# but `prbs status`; init, tune, eye and prbs's tests are long requests, with
# their progress and Ctrl-C.

from zesdr_client.words import RADIO_CHANNELS, RADIO_MODES, REQUEST_FIELD_MAX

from ..grammar import Choice, Form, Literal, Number, Optional, command

PORT_ONE_CHANNEL = "1r1t"                      # init's word for 1R1T; init alone is 2R2T.
PORT_PRBS_MODES = {"rx": "PRBS_MODE_RX", "loopback": "PRBS_MODE_LOOPBACK"}   # prbs's checked tests.


def two_channels(values):
    """init alone: the chip in 2R2T, both channels each way."""
    return {"mode": RADIO_MODES["2r2t"]}


command(Form("reset"))
command(Form("init", build=two_channels),
        Form("init", Choice("mode", {PORT_ONE_CHANNEL: RADIO_MODES[PORT_ONE_CHANNEL]}),
             Number("rx_channel", "RX", *RADIO_CHANNELS), Number("tx_channel", "TX", *RADIO_CHANNELS)))
command(Form("tune", Optional(Number("words", "WORDS", 1, REQUEST_FIELD_MAX))))
command(Form("eye", Optional(Number("words", "WORDS", 1, REQUEST_FIELD_MAX))))
command(Form("port"))
command(Form("prbs_start", Choice("mode", PORT_PRBS_MODES), Optional(Number("words", "WORDS", 0, REQUEST_FIELD_MAX))),
        Form("prbs_tx", Literal("tx")),
        Form("prbs_status", Literal("status")),
        Form("prbs_stop", Literal("stop")))
