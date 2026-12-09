/*
 * config.h: what is fixed when the recorder is compiled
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
 * Every compile-time setting of the recorder in one place: the sizes of
 * its buffers and rings, its timings, the display's width, and the defaults
 * of the settings file's keys. Change one here and every module follows.
 */

#ifndef __ZESDR_PLAY_UTIL_CONFIG_H__
#define __ZESDR_PLAY_UTIL_CONFIG_H__

#include <climits>
#include <cstddef>
#include <cstdint>

#include "net/udp_ring.h"
#include "zesdr_constants.h"

namespace record {

// ---- Receiving (receiver.h) ----

// Bytes for one datagram: more than the largest MTU's UDP payload (8972).
const size_t kSlotBytes = 9216;

// Datagrams a Block holds, the unit handed from receiving to splitting.
const size_t kBlockSlots = 512;

// io_uring's completions (one a datagram, room for many before they are
// reaped), and the most buffers its receive area takes (udp_ring.h).
const unsigned kCompletionEntries = 16384;
const size_t kMaxBuffers = UDP_RING_BUFFERS_MAX;

// The longest a receive call collects into one Block, in milliseconds: the
// live figures and the take's limits are looked at this often.
const int kTickMs = 200;

// ---- Writing (writer.h) ----

// Zeros written at a time for a run of lost frames, in samples.
const size_t kZeroSamples = 1 << 16;

// ---- The take (take.h) ----

// The longest gap in the counter that is filled with zeros, in seconds of
// input; a longer one ends the take.
const double kMaxGapSeconds = 1.0;

// ---- Playing (app/player.h, play/pacing/pacing.h, net/sender.h) ----

// The milliseconds after which the board announces its space while it
// sends nothing else (stream_idle), which the tool sets for a play: ten
// announcements in a default lead, so that the board's counter is known
// to within a hundredth of a second.
const unsigned kPlayIdleMs = 10;

// What was sent this long before an announcement was heard may not be in
// it: it was on its way to the ring when the board announced its space
// (the Python library's IQ_ON_THE_WAY), in seconds.
const double kOnTheWaySeconds = 0.01;

// How much faster than the samples' rate the send's own clock lets the
// sets go (play/pacing/pacing.h): 2 % faster, so that a send that fell
// behind catches up within the lead, 100 ms behind in 5 s, and at 780
// Mbit/s on the wire stays under the board's gigabit.
const double kPlayPace = 1.02;

// Packets sent in one sendmmsg at most: a burst of 12 KiB at most at
// this computer's link, which may be faster than the board's.
const unsigned kSendBatch = 8;

// ---- The display (status.h) ----

const int kStatusMs = 500;      // how often the live figures are redrawn
const int kBarWidth = 40;       // the progress bar's cells

// ---- The settings' defaults (settings/settings.h) ----

const char kDefaultBind[] = "0.0.0.0";
const char kDefaultDirectory[] = "build/zesdr-play/";   // then <date>-<time>
const double kDefaultIdleSeconds = 10;
const size_t kDefaultSocketMiB = 256;
const size_t kDefaultRingMiB = 64;
const size_t kDefaultFileBufferMiB = 16;

// [radio] mode's words, [record] source's, and [spectrum] delay's default,
// the band plan's (the shared constants', ARCH-098).
const char kMode2r2t[] = "2r2t";
const char kMode1r1t[] = "1r1t";
const char kSourceIq[] = "iq";
const char kSourceDownmix[] = "downmix";
const char kSourceSpectrum[] = "spectrum";
const uint32_t kDefaultSpectrumDelay = ZESDR_BAND_PLAN_DELAY;

// [play]'s lead in seconds and its repeat: a tenth of a second ahead of
// the board's counter, as the Python library's examples have it, and the
// file played once.
const double kDefaultPlayLead = 0.1;
const uint64_t kDefaultPlayRepeat = 1;

// ---- The settings' ranges (settings/reader.cc) ----

// The highest of each, in MiB for a size: the socket's buffer is asked for
// as an int of bytes (SO_RCVBUF), which the kernel caps at INT_MAX / 2
// before it doubles it for its bookkeeping (socket(7)); the receive area
// holds kMaxBuffers buffers, a file's buffer is one allocation of at most a
// GiB.
const int kPortMax = 65535;
const size_t kSocketMiBMax = static_cast<size_t>(INT_MAX / 2) >> 20;
const size_t kRingMiBMax = kMaxBuffers * kSlotBytes >> 20;
const size_t kFileBufferMiBMax = 1024;

// The largest whole number of Hz a key takes, the largest a double holds
// exactly (2^53), and the largest a request's 32-bit count takes: a rate,
// a bandwidth, a scan's samples.
const double kWholeHzMax = static_cast<double>(ZESDR_WHOLE_HZ_MAX);
const int64_t kRequestFieldMax = UINT32_MAX;

// The longest lead in seconds: an hour, far more than the board's ring
// holds at any rate, and within the counter's 64 bits at every rate.
const double kPlayLeadMax = 3600;

// The largest gain in dB of either sign that a request's thousandths of a
// dB, a 32-bit number, hold; the chip's range is the server's to judge.
const double kGainDbMax = ZESDR_GAIN_DB_MAX;
// Thousandths of a dB in a dB: a gain on the wire.
const double kGainMdbPerDb = 1000;


// ---- The socket buffer's warning (recorder.cc) ----

// A socket buffer set below this is warned of: it bridges less than 0.54 s
// of a full gigabit link while the receive waits for a block, and packets
// are lost behind a stall of the disk or the scheduler. The clients' one
// figure, the shared constants'
// ZESDR_SOCKET_BUFFER_SIZE, in MiB (ARCH-098): the Python client warns at
// the same.
const size_t kWarnSocketMiB = ZESDR_SOCKET_BUFFER_SIZE >> 20;

// The kernel's limit of a socket's receive buffer, in bytes.
const char kRmemMaxPath[] = "/proc/sys/net/core/rmem_max";

}  // namespace record

#endif /* __ZESDR_PLAY_UTIL_CONFIG_H__ */
