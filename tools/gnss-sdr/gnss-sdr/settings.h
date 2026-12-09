/*
 * settings.h: the settings the GNSS receiver's files share
 *
 * Copyright (c) 2026 Milosch Meriac <meriac@bitqan.ae>
 *    developed at Bitqan Systems Design (bitqan.ae)
 *         From Idea to Manufacturable Product
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * SPDX-License-Identifier: Apache-2.0
 *
 * Every value that more than one file of the configuration uses, in one
 * place. Change a setting here and every system follows.
 *
 * The recording's own names come from the Makefile, as one definition each
 * (the preprocessor would split a name it put together itself):
 *   DMX_FILE0, DMX_FILE1, DMX_FILE2  the three .sc16 files of the recording
 *   DMX_OUTPUT                       the directory everything is written to
 */

#ifndef DMX_FILE0
#error "run through make gnss-sdr-decode RECORDING=<prefix>: it names the files"
#endif

// ---- The recording ----------------------------------------------------


// gnss-sdr runs every channel at one rate: the highest of the three. The
// recorder writes all three files at it (zesdr-play's common_rate:
// streams 0 and 1 interpolated, which changes neither their signal nor
// their noise, nor any phase); gnss-sdr's own resamplers cannot.
#define DMX_INTERNAL_RATE 15360000

// Where each signal sits in its stream. A downmixer centres on a whole
// step of 60 kHz, so B1I (1561.098 MHz) lies 18 kHz above stream 0's
// centre and GLONASS's channel 0 (1602 MHz) 300 kHz above stream 2's.
// gnss-sdr expects both at 0 Hz: the streams are shifted by these.
#define DMX_B1I_OFFSET 18000
#define DMX_GLONASS_OFFSET 300000

// ---- Acquisition ------------------------------------------------------

// The Doppler search, in Hz either side of a signal's frequency.
#define DMX_DOPPLER_MAX 12000

// The chance that noise alone passes for a satellite in one search. Low:
// a false satellite holds a channel until its C/N0 falls below the limit.
#define DMX_PFA 0.001

// ---- Tracking ---------------------------------------------------------

// The carrier loop: its bandwidth in Hz and its order.
#define DMX_PLL_BW 50.0
#define DMX_PLL_ORDER 3

// The code loop: narrow, the carrier loop steers it.
#define DMX_DLL_BW 2.0

// A satellite is dropped below this C/N0, in dB-Hz.
#define DMX_CN0_MIN 30

// Each channel's correlators to a file DMX_OUTPUT/trk_<signal>_<n>.dat,
// with the C/N0 of every epoch: true to keep them.
#define DMX_TRACKING_DUMP true
