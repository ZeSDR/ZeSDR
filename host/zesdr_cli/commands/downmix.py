#
# downmix.py: the downmixers: downmix and its forms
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
# The commands of the server's domain downmix: `downmix`, the four downmixers
# read; `downmix N rx1|rx2 FREQ DECIMATION`, downmixer N set to the band around
# FREQ Hz from the receive LO, negative below it, decimated; `downmix N off`.
# All but the read are the holder's. The downmixers' count, their channels and
# their decimations are zesdr_client.words', from the format's description; the
# frequency's step and its half-rate bound are the server's to check.

from zesdr_client.words import DMX_CHANNELS, DMX_DECIMATIONS, DMX_MIXERS, REQUEST_FIELD_MAX

from ..grammar import Choice, Form, Frequency, Literal, Number, command

DOWNMIX_N = Number("downmixer", "N", 0, DMX_MIXERS - 1)
DOWNMIX_DECIMATIONS = {str(d): d for d in DMX_DECIMATIONS}      # DECIMATION's words.

command(Form("downmix_get"),
        Form("downmix_set", DOWNMIX_N, Choice("channel", DMX_CHANNELS),
             Frequency("frequency_hz", "FREQ", -REQUEST_FIELD_MAX, REQUEST_FIELD_MAX),
             Choice("decimation", DOWNMIX_DECIMATIONS, "DECIMATION")),
        Form("downmix_off", DOWNMIX_N, Literal("off")))
