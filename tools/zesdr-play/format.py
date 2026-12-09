#
# format.py: the record of a spectrum that zesdr-play stores, plain data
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
# The one structure zesdr-play defines (REQ-HOST-001): a record of
# PREFIX.spectra, one spectrum that the recorder joined from the spectrum
# engine's datagrams (bitqan/spectrum_engine/format.py, the format `spectrum`).
# It is described once, here, beside the tool that stores it, as plain data in
# the catalogue's schema (FMT-001, ARCH-042): the recorder's C++ header
# (spectra_format.h) and the Python readers (zesdr_formats.py) are made from it
# by the gateware release's generator, formats.py, which reads a tool's
# description from tools/ (--tools). The record is a head and the bins: the
# head the spectrum's facts, the bins all of 16 bits whatever width they were
# sent with. Every number of more than one byte is little-endian by the
# library's one rule of placement (FMT-002, ARCH-041). Like every description
# it imports the classes alone.

from bitqan.common.format import Element, Field, Format, Value

SPECTRA = Format(
    name="spectra",
    summary="One spectrum as zesdr-play stores it, a record of PREFIX.spectra: its head, then its "
            "bins from the take's first bin on.",
    fields=(
        Field("sample_counter", 64, "uint",
              "The time of the spectrum's first sample: the time base's count, as the datagrams "
              "carried it."),
        Field("band", 8, "uint", "The spectrum's band, 0 to 7."),
        Field("fft_size", 8, "uint", "N: the spectrum has 2^N bins; the take's."),
        Field("width", 8, "uint", "The bits a bin was sent with; the take's.",
              values=(Value("bits8", 8, "Each bin was bits 15 to 8 of its value."),
                      Value("bits16", 16, "Each bin was its 16-bit value."))),
        Field("scale", 8, "uint", "The scale of the bins' values; the take's.",
              values=(Value("log2", 0, "log2 of the power, in the format spectrum's steps (log2_steps)."),
                      Value("linear", 1, "The magnitude, shifted right by `shift`."))),
        Field("shift", 8, "uint", "The linear scale's right shift, 0 to 63; the take's."),
        # Three bytes of 0 to the head's 16, as two fields of whole
        # struct widths, so that the head reads as one struct and dtype.
        Field("reserved", 8, "reserved"),
        Field("reserved", 16, "reserved"),
    ),
    elements=(
        Element("bin", "A bin: its 16-bit value, a bin sent in 8 bits as its byte shifted left by 8.",
                (Field("value", 16, "uint", "The bin's value."),)),
    ),
)

FORMATS = (SPECTRA,)
