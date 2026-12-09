/*
 * description.h: PREFIX.json: what the take's files hold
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
 * The JSON file beside the recording. For samples: the format, the files'
 * layout (a file per stream, or the streams multiplexed) and whether the
 * streams were brought to a common rate, the source (the plain stream or
 * the downmixers), when the take began, the input rate and the first
 * counter, the packets taken, lost and ignored, the bytes received and on
 * the wire, the datagrams dropped at the socket and the receive area's
 * refills, why the take ended, and for each stream its file, its position
 * in it (when several share one, multiplex), its channel, decimation,
 * interpolation factor, rate and samples; and when zesdr-play set the
 * downmixers up itself, all the waterfall draws them by (ARCH-124): the
 * receive LO, rate, gain and bandwidth, each stream's name, text, offset
 * and centre, and [waterfall]'s signals. For
 * spectra: the format and the source, when the take began, the records'
 * settings and size, the spectra written and incomplete, the datagrams
 * taken, lost and ignored, the bytes and the receive's losses as for
 * samples, why the take ended, and the rate with a bin's width in Hz when
 * [record] rate gave it; and when zesdr-play set the scan up itself, all
 * the waterfall draws it by (ARCH-123): the plan it laid, the scan's
 * timing, the receive gain and bandwidth, and [waterfall]'s signals. A
 * take that plays has a `play` table beside these, or alone where it only
 * plays.
 */

#ifndef __ZESDR_PLAY_METADATA_DESCRIPTION_H__
#define __ZESDR_PLAY_METADATA_DESCRIPTION_H__

#include <cstdint>
#include <map>
#include <string>
#include <vector>

#include "server/radio/band_plan.h"
#include "settings/settings.h"
#include "take/spectrum_take.h"
#include "take/take.h"

namespace record {

// One stream of the take and where it went.
struct StreamFile {
    int stream;
    std::string path;
    size_t position;                // its place among the file's channels
    size_t channels;                // the file's channels
    int factor;                     // interpolated so many times (1: not)
    uint64_t samples;
};

struct TakeTotals {
    std::string started;            // the first packet's local time
    std::string ended;              // why the take ended
    uint64_t passed_over;           // packets before the take's first
    double rate;                    // input instants a second; 0: not given (spectra)
    uint64_t payload;               // UDP payload bytes received
    uint64_t wire;                  // the bytes they took on the wire
    uint64_t socket_dropped;        // datagrams the kernel dropped at the socket
    uint64_t ring_refills;          // times the receive area had no buffer free
};

// What a play did (app/player.h): the file, the transmit channels, the
// first set's counter, the file's sets sent and the zeros that filled the
// last packet, the packets and their bytes, the seconds from the first
// send to the last, the waits for space; and the stream's counts of them,
// when they were read (`counted`), and what none of them counts: the
// packets lost on their way to the board (lost()).
struct PlayTotals {
    std::string file;
    const char *kind;               // "WAV" or "sc16"
    unsigned channels;              // a bit each
    uint64_t first_counter, sets, zeros, packets, payload, wire;
    double seconds;
    uint64_t waits;
    bool counted;
    uint64_t played, late, overflowing, refused, flushed;

    // The packets sent that no count of the stream has: lost between this
    // computer and the stream (a switch, the board's port), read from the
    // others as the stream's balance of transmit gives them.
    uint64_t lost() const
    {
        const uint64_t counted = played + late + overflowing + refused + flushed;
        return packets > counted ? packets - counted : 0;
    }
};

// The receive settings as the board reported them once zesdr-play set the
// radio up (rx_get): the LO and the rate in Hz, which a take of spectra
// leaves out (its plan holds them), the gain on each channel and the
// bandwidth.
struct ReceiveDescription {
    uint64_t lo;                    // Hz
    uint64_t rate;                  // Hz
    std::vector<int32_t> gain_mdb;  // thousandths of a dB, a channel each
    uint64_t bandwidth;             // Hz
};

// The scan as zesdr-play set it up (server/radio/source.h), all the
// waterfall draws a take of spectra by (ARCH-123): the plan laid, the
// timing committed, the receive gain and bandwidth, and [waterfall]'s
// signals.
struct ScanDescription {
    BandPlan plan;
    ScanSettings scan;
    ReceiveDescription rx;
    std::vector<Signal> signals;
};

// One downmixer as zesdr-play set it up: its table's name and text, and
// its offset from the LO in Hz as the board reported it (downmix_set's
// reply, the board's step applied).
struct DownmixerDescription {
    std::string name;
    std::string text;
    int64_t offset;
};

// The downmixers as zesdr-play set them up, all the waterfall draws a take
// of their samples by (ARCH-124): the receive settings, each downmixer by
// its number, and [waterfall]'s signals.
struct DownmixDescription {
    ReceiveDescription rx;
    std::map<int, DownmixerDescription> downmixers;
    std::vector<Signal> signals;

    // Downmixer `n`; null where none of that number was set up.
    const DownmixerDescription *of(int n) const;

    // A downmixer's centre in Hz: the receive LO and its offset.
    int64_t centre(const DownmixerDescription &d) const { return static_cast<int64_t>(rx.lo) + d.offset; }
};

// Writes `path`, a new file; throws when it exists or cannot be written.
// `play` is the play beside the take, in full duplex; null for none.
// `downmix` the downmixers zesdr-play set up, null where another client
// did or for the IQ stream.
void write_description(const std::string &path, const Take &take, const TakeTotals &totals,
                       const std::vector<StreamFile> &files, const PlayTotals *play,
                       const DownmixDescription *downmix);

// The description of a take that only played: when it began, why it
// ended, and the play.
void write_play_description(const std::string &path, const TakeTotals &totals, const PlayTotals &play);

// The same for a take of spectra, whose file holds `spectra` records;
// `scan` the scan zesdr-play set up, null where another client did.
void write_spectrum_description(const std::string &path, const SpectrumTake &take, const TakeTotals &totals,
                                uint64_t spectra, const ScanDescription *scan);

}  // namespace record

#endif /* __ZESDR_PLAY_METADATA_DESCRIPTION_H__ */
