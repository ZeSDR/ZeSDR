#
# net.py: the slots: slot and its forms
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
# The commands of the server's domain net: `slot`, the eight UDP slots read;
# `slot N linux PORT`, a slot bound to Linux on the board; `slot N ethernet
# PORT REMOTE REMOTE_PORT REMOTE_MAC [board ADDRESS]`, its stream to a computer
# on the network; `slot N ethernet PORT client REMOTE_PORT [board ADDRESS]`,
# the same to the computer this command runs on, which the server finds as the
# connection's peer, its MAC address in the board's neighbour table
# (slot_ethernet's to_client); `slot N off`; `net`, the shared path's settings
# and counts; `net mtu rx|linux|sdr BYTES`, a limit of a packet's size; `net
# burst SDR LINUX`, the wire shared between the slots and Linux. All but the
# reads are the holder's. The MTUs' and the bursts' ranges are the gateware's,
# which no generated file of the client holds: here a request's 32-bit field,
# and the server refuses beyond them.

from zesdr_client.words import REQUEST_FIELD_MAX

from ..grammar import Address, Choice, Form, Literal, Mac, Number, Optional, command

NET_SLOTS = (0, 7)                             # The slots; Linux's binding of 0 the server refuses.
NET_PORTS = (1, 65535)                         # A UDP port.

NET_SLOT = Number("slot", "N", *NET_SLOTS)
NET_PORT = Number("port", "PORT", *NET_PORTS)
NET_REMOTE_PORT = Number("remote_port", "REMOTE_PORT", *NET_PORTS)
NET_BOARD = Optional(Literal("board"), Address("board", "ADDRESS"))
NET_LIMITS = {"rx": "MTU_LIMIT_RX", "linux": "MTU_LIMIT_LINUX", "sdr": "MTU_LIMIT_SDR"}   # net mtu's limits.

command(Form("slot_get"),
        Form("slot_linux", NET_SLOT, Literal("linux"), NET_PORT),
        Form("slot_ethernet", NET_SLOT, Literal("ethernet"), NET_PORT, Address("remote", "REMOTE"), NET_REMOTE_PORT,
             Mac("remote_mac", "REMOTE_MAC"), NET_BOARD),
        Form("slot_ethernet", NET_SLOT, Literal("ethernet"), NET_PORT, Choice("to_client", {"client": True}, "client"),
             NET_REMOTE_PORT, NET_BOARD),
        Form("slot_off", NET_SLOT, Literal("off")))
command(Form("net_get"),
        Form("net_mtu", Literal("mtu"), Choice("limit", NET_LIMITS), Number("bytes", "BYTES", 0, REQUEST_FIELD_MAX)),
        Form("net_burst", Literal("burst"), Number("sdr", "SDR", 0, REQUEST_FIELD_MAX),
             Number("linux", "LINUX", 0, REQUEST_FIELD_MAX)))
