/*
 * settings.h: what a take is set to: the settings file's tables in their types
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
 * What a take is set to, as the settings file gives it (reader.h), its tables'
 * keys in their types, each with its default from config.h: [take] the take as
 * a whole, [record] what is received and how it is written, [server] the radio
 * server and the login, [radio] the radio set up through it, [downmix.*]
 * and [spectrum] the downmixers and the scan a take records, [play] the file
 * played on the transmitter, [waterfall] the signals the waterfall draws,
 * which a take of spectra or of the downmixers records (ARCH-121, ARCH-123,
 * ARCH-124). The login's key of the command line (-k) is kept beside them,
 * and takes the place of [server]'s key and token; the command line's other
 * values (-p, -d, --fingerprint) are put in their keys' place.
 */

#ifndef __ZESDR_PLAY_SETTINGS_SETTINGS_H__
#define __ZESDR_PLAY_SETTINGS_SETTINGS_H__

#include <cstddef>
#include <cstdint>
#include <map>
#include <string>
#include <utility>
#include <vector>

#include "server/radio/bands.h"
#include "util/config.h"

namespace record {

// What gives [server] device when no option does, as a failure names it.
const char kDeviceFromSettings[] = "[server] device";

// [take]: the take as a whole.
struct TakeSettings {
    int port;                       // the UDP port the slot sends to; 0: not given (with [server]: the system's)
    std::string bind;               // this computer's address to receive on
    std::string out;                // the files' prefix
    double seconds;                 // the take's length; 0: until Ctrl-C
    double idle;                    // the take ends after this long without a packet; 0: never
    double mbit;                    // the link's speed, for its share; 0: not shown
    bool silent;                    // no live figures, no progress bar, no summary
    bool plain;                     // no colour, ASCII alone

    TakeSettings();
};

// [record]: what is received and how it is written. `rate` has no default:
// the packets do not carry it. A take of samples needs it, and refuses to
// start without it; a take of spectra takes it when it is given
// (recorder.h). With [radio] rate it is that rate unless it is given.
struct RecordSettings {
    double rate;                    // input instants a second; 0: not given
    size_t buffer_mib;              // the socket's receive buffer
    size_t ring_mib;                // io_uring's receive area
    size_t file_buffer_mib;         // each file's write buffer
    bool common_rate;               // every file at the highest rate among the streams
    bool multiplex;                 // the streams interleaved in one file (at a common rate)
    bool sigmf;                     // a SigMF metadata file beside each data file
    std::map<std::string, double> frequency;   // a stream's centre in Hz, by its name ("rx1", "b1i")
    std::string source;             // with [server]: kSourceIq, kSourceDownmix or kSourceSpectrum
    unsigned channels;              // the IQ stream's channels, a bit each; 0: the mode's
    bool given;                     // the table is in the file

    RecordSettings();
};

// [server]: the radio server and the login (ARCH-101, ARCH-105, ARCH-106).
struct ServerSettings {
    bool given;                     // the table is in the file: the radio set up through the server
    std::string device;             // HOST or HOST:PORT; "": ZESDR_ADDRESS, else the default
    std::string device_from;        // what gave it, as a failure names it: "[server] device" or "-d"
    std::string key;                // the OpenSSH Ed25519 key file; "": not given
    std::string token;              // a token, in place of a key; "": none
    std::string fingerprint;        // the certificate's SHA-256 a first pin takes; "": none

    ServerSettings() : given(false), device_from(kDeviceFromSettings) {}
};

// [radio] rx and tx: one direction's settings; a frequency of 0 and an
// empty gain are not given, and not set.
struct PathSettings {
    unsigned channel;               // in 1R1T the direction's channel, 1 or 2
    double lo;                      // the LO in Hz
    double bandwidth;               // the RF bandwidth in Hz
    std::vector<double> gain;       // dB: one for every channel, or one per channel of the mode

    PathSettings() : channel(1), lo(0), bandwidth(0) {}
};

// [radio]: the chip set up anew (init and tune), then its settings.
struct RadioSettings {
    bool given;                     // the table is in the file
    std::string mode;               // kMode2r2t or kMode1r1t
    double rate;                    // the receive sample rate in Hz; 0: not given
    PathSettings rx, tx;

    RadioSettings() : given(false), mode(kMode2r2t), rate(0) {}

    // The channels a direction has in the mode: 2 in 2R2T, 1 in 1R1T.
    size_t channels() const { return mode == kMode2r2t ? 2 : 1; }
};

// [downmix.<name>]: one downmixer's band, named as a band is (ARCH-124).
struct DownmixerSettings {
    std::string name;               // the table's name ("b1i"), its stream's in the take
    std::string text;               // what the band is, for people ("BeiDou B1I")
    std::string channel;            // "rx1" or "rx2"
    double offset;                  // the band's centre from the receive LO, in Hz
    unsigned decimation;            // 4, 8, 16 or 32
};

// [spectrum]: the scan, as the band plan takes it (radio/band_plan.h):
// a named band (radio/bands.h) or ranges, and the scan's timing in samples.
struct SpectrumSettings {
    bool given;                     // the table is in the file
    std::string preset;             // a named band; "": `ranges`
    std::vector<std::pair<double, double> > ranges;   // [start, stop] in Hz, each a block
    std::vector<BandBlock> preset_blocks;   // the named band's blocks, as the reader resolves `preset`
    uint32_t dwell;                 // samples a band; 0: one frame after the delay
    uint32_t delay;                 // samples left out after each hop
    uint32_t scan_wait;             // samples between scans

    SpectrumSettings();
};

// [play]: the file played on the transmitter, with [server] alone
// (app/player.h). `channels` is the mode's transmit channels unless it is
// given (Settings::complete).
struct PlaySettings {
    bool given;                     // the table is in the file
    std::string file;               // a 16-bit WAV, or a recording's .sc16 beside its .json
    unsigned channels;              // transmit's channels, a bit each
    double lead;                    // seconds ahead of the board's counter (play/pacing/pacing.h)
    uint64_t repeat;                // times the file is played; 0: until the take ends

    PlaySettings();
};

// [waterfall] signals: one signal the waterfall draws, its main lobe.
struct Signal {
    std::string group;              // the group it is drawn with ("GPS")
    std::string name;               // its name on its bar ("L1")
    uint64_t centre;                // its centre in Hz
    uint64_t half_width;            // half its main lobe's width in Hz
};

struct Settings {
    TakeSettings take;
    RecordSettings record;
    ServerSettings server;
    RadioSettings radio;
    std::map<unsigned, DownmixerSettings> downmix;   // by the downmixer's number
    SpectrumSettings spectrum;
    PlaySettings play;
    std::vector<Signal> signals;    // [waterfall] signals, in order; none without them
    std::string key;                // the login's key file from -k; "": not given

    // Whether the take receives: always without [play], and beside it
    // only when [record] is given too (full duplex).
    bool records() const { return !play.given || record.given; }

    // What follows from the keys once all are read: one file is at one
    // rate (multiplex sets common_rate), the record's rate is the radio's
    // unless it is given, the source the server starts is the IQ stream
    // where the take receives and names none, transmit's channels are the
    // mode's unless they are given, and the files' prefix without [take]
    // out is kDefaultDirectory and the time now.
    void complete();
};

}  // namespace record

#endif /* __ZESDR_PLAY_SETTINGS_SETTINGS_H__ */
