#
# spectrum.py: the spectrum engine: fastlock, spectrum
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
# The commands of the server's domain spectrum: `fastlock SLOT FREQ`, the
# receive LO stored as a fast-lock profile (ARCH-027); `spectrum`, the engine's
# registers and counts read; `spectrum BANDS DWELL DELAY [scan_wait SCAN_WAIT]
# [blocks START SIZE COUNT WIDTH [log2 | linear SHIFT]]`, the scan started;
# `spectrum off`, stopped. All but the read are the holder's. A scan's blocks
# are a message of their own in the request (SpectrumBlocks), into which
# scan_fields puts their words.

from zesdr_client.words import (REQUEST_FIELD_MAX, SPECTRUM_BINS_MAX, SPECTRUM_BLOCKS_MAX, SPECTRUM_LINEAR_SHIFT_MAX,
                                SPECTRUM_WIDTHS)
from zesdr_client.zesdr_constants import ZESDR_BAND_PLAN_BANDS, ZESDR_RADIO_LO_MAX, ZESDR_RADIO_LO_MIN

from ..grammar import Choice, Form, Frequency, Literal, Number, Optional, command

SPECTRUM_BLOCK_FIELDS = ("start", "size", "count", "width", "scale", "shift")   # SpectrumBlocks'.

SPECTRUM_SCAN = (Number("bands", "BANDS", 1, ZESDR_BAND_PLAN_BANDS), Number("dwell", "DWELL", 1, REQUEST_FIELD_MAX),
                 Number("delay", "DELAY", 0, REQUEST_FIELD_MAX),
                 Optional(Literal("scan_wait"), Number("scan_wait", "SCAN_WAIT", 0, REQUEST_FIELD_MAX)))
SPECTRUM_BLOCKS_WORDS = (Literal("blocks"), Number("start", "START", 0, SPECTRUM_BINS_MAX),
                         Number("size", "SIZE", 1, SPECTRUM_BINS_MAX), Number("count", "COUNT", 1, SPECTRUM_BLOCKS_MAX),
                         Choice("width", SPECTRUM_WIDTHS, "WIDTH"))


def scan_fields(values):
    """spectrum_start's fields from the words' `values`: the blocks' in
    their message, `blocks`."""
    blocks = {key: values.pop(key) for key in SPECTRUM_BLOCK_FIELDS if key in values}
    return dict(values, blocks=blocks)


command(Form("fastlock", Number("slot", "SLOT", 0, ZESDR_BAND_PLAN_BANDS - 1), Frequency("hz", "FREQ", ZESDR_RADIO_LO_MIN, ZESDR_RADIO_LO_MAX)))
command(Form("spectrum_get"),
        Form("spectrum_stop", Literal("off")),
        Form("spectrum_start", *SPECTRUM_SCAN),
        Form("spectrum_start", *SPECTRUM_SCAN, *SPECTRUM_BLOCKS_WORDS,
             Optional(Choice("scale", {"log2": "SCALE_LOG2"})), build=scan_fields),
        Form("spectrum_start", *SPECTRUM_SCAN, *SPECTRUM_BLOCKS_WORDS, Choice("scale", {"linear": "SCALE_LINEAR"}),
             Number("shift", "SHIFT", 0, SPECTRUM_LINEAR_SHIFT_MAX), build=scan_fields))
