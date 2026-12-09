#
# iq.py: the IQ stream: stream and its forms, wav and its files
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
# The commands of the server's domain iq: `stream`, the IQ stream's state,
# read; `stream rx CHANNELS [SETS]`, `stream tx on|off`, `stream idle MS` and
# `stream duplex on|off`, its settings; `wav tx`, `wav rx` and `wav duplex`,
# WAV files sent and received over slot 1 bound to Linux on the board, long
# requests. The server opens no file a client names (ARCH-102): the command
# line reads a file to send and puts its bytes in the request (build), and
# writes the file a reply holds (after), made new: a name that exists is
# refused before the request is sent, and again when the file is written,
# should it have appeared meanwhile. The reply's line names the file written in
# place of its bytes.

import errno
from pathlib import Path

from zesdr_client.words import IQ_MASK_MAX, IQ_SETS_MAX
from zesdr_client.zesdr_constants import ZESDR_IQ_WAV_RATE_MAX

from ..grammar import GRAMMAR_ON_OFF, Choice, File, Form, Frequency, Literal, Number, Optional, command
from ..render import fields_of

IQ_IDLE_MAX = 2000                             # stream idle's milliseconds at most.
IQ_COUNTER_MAX = 2**64 - 1                     # The 64-bit sample counter.
WAV_SETS_MAX = 2**20                           # Sets of a WAV file at most: 1048576.
WAV_SETTLE_MAX = 2_000_000                     # settle's microseconds at most.
WAV_FILE = "file"                              # The reply's field of a received file, and the line's.

IQ_MASK = (1, IQ_MASK_MAX)                     # A channel mask of a WAV run: 1, 2 or 3.
WAV_AT = Optional(Literal("at"), Number("at", "COUNTER", 0, IQ_COUNTER_MAX))
WAV_SETTLE = Optional(Literal("settle"), Number("settle_us", "US", 0, WAV_SETTLE_MAX))
WAV_RATE = Optional(Literal("rate"), Frequency("rate_hz", "HZ", 1, ZESDR_IQ_WAV_RATE_MAX))


def made_new(path):
    """`path`, refused when it exists: a received file is made new.
    FileExistsError otherwise."""
    if path.exists():
        raise FileExistsError(errno.EEXIST, "it exists, and a received file is made new", str(path))
    return path


def write(path, data):
    """`data` into the new file `path`, by exclusive creation:
    FileExistsError when it appeared meanwhile; a write that fails leaves
    no file and raises on."""
    with open(path, "xb") as f:
        try:
            f.write(data)
        except BaseException:
            f.close()
            Path(path).unlink()
            raise


def to_send(values):
    """wav tx's fields: FILE's bytes in `file`."""
    return dict(values, file=values[WAV_FILE].read_bytes())


def to_receive(values):
    """wav rx's fields: FILE refused when it exists, and left out."""
    made_new(values[WAV_FILE])
    return {key: value for key, value in values.items() if key != WAV_FILE}


def to_duplex(values):
    """wav duplex's fields: RXFILE refused when it exists, and left out;
    TXFILE's bytes in `tx_file`."""
    made_new(values["rx_file"])
    fields = {key: value for key, value in values.items() if key != "rx_file"}
    return dict(fields, tx_file=values["tx_file"].read_bytes())


def sent(values, reply):
    """wav tx's line: the reply's fields but the file it holds none of."""
    fields = fields_of(reply)
    fields.pop(WAV_FILE, None)
    return fields


def received(path, reply):
    """The reply's file written to `path`, made new; the reply's fields
    with `file` naming it."""
    write(path, reply.file)
    return dict(fields_of(reply), **{WAV_FILE: str(path)})


def received_rx(values, reply):
    """wav rx's line, its file written to FILE."""
    return received(values[WAV_FILE], reply)


def received_duplex(values, reply):
    """wav duplex's line, its file written to RXFILE."""
    return received(values["rx_file"], reply)


def wav_forms():
    """wav's forms: tx, rx, and duplex with TXCHANNELS alone or with
    RXCHANNELS."""
    duplex = (Literal("duplex"), File("tx_file", "TXFILE"), File("rx_file", "RXFILE"))
    return (Form("wav_tx", Literal("tx"), File(WAV_FILE, "FILE"), Optional(Number("channels", "CHANNELS", *IQ_MASK)),
                 WAV_AT, WAV_SETTLE, build=to_send, after=sent),
            Form("wav_rx", Literal("rx"), File(WAV_FILE, "FILE"), Number("sets", "SETS", 1, WAV_SETS_MAX),
                 Optional(Number("channels", "CHANNELS", *IQ_MASK)), WAV_SETTLE, WAV_RATE, build=to_receive,
                 after=received_rx),
            Form("wav_duplex", *duplex, Optional(Number("tx_channels", "TXCHANNELS", *IQ_MASK)), WAV_AT, WAV_SETTLE,
                 WAV_RATE, build=to_duplex, after=received_duplex),
            Form("wav_duplex", *duplex, Number("tx_channels", "TXCHANNELS", *IQ_MASK),
                 Number("rx_channels", "RXCHANNELS", *IQ_MASK), WAV_AT, WAV_SETTLE, WAV_RATE, build=to_duplex,
                 after=received_duplex))


command(Form("stream_get"),
        Form("stream_rx", Literal("rx"), Number("channels", "CHANNELS", 0, IQ_MASK_MAX),
             Optional(Number("sets", "SETS", 1, IQ_SETS_MAX))),
        Form("stream_tx", Literal("tx"), Choice("on", GRAMMAR_ON_OFF)),
        Form("stream_idle", Literal("idle"), Number("ms", "MS", 0, IQ_IDLE_MAX)),
        Form("stream_duplex", Literal("duplex"), Choice("on", GRAMMAR_ON_OFF)))
command(*wav_forms())
