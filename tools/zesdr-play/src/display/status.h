/*
 * status.h: what the recorder shows: its start, the live figures, the summary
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
 * On a terminal, every kStatusMs: the packets a second and their size, the
 * rate on the wire (every Ethernet overhead counted, common.h's wire_bytes)
 * with its share of the link when `mbit` gives the link's speed, the rate
 * written (more than received when streams are interpolated), the packets
 * lost so far and the blocks queued; with a take's length (`seconds`) a
 * progress bar to 100 % under them, with the time left. While a file
 * plays, transmit's line under receive's: the rate on the wire, its share
 * of the link, the packets a second and the waits for the board's space.
 * Before them the start's lines and after them the summary, a line for
 * each figure under its label, the play's among them.
 *
 * Styled on a terminal that has colour (not TERM=dumb, no NO_COLOR): values
 * bold, units and separators dim, the lost green or red, the bar cyan on a
 * dim track. `plain` keeps it to plain ASCII, no colour, the bar of # and -.
 * On anything but a terminal the start and the summary alone, plain; with
 * `silent` nothing but an error: the project's one style for a tool's
 * terminal output, an error under the label Error in red.
 */

#ifndef __ZESDR_PLAY_DISPLAY_STATUS_H__
#define __ZESDR_PLAY_DISPLAY_STATUS_H__

#include <cstdint>
#include <string>

#include "metadata/description.h"

namespace record {

// The take's figures so far.
struct Figures {
    double seconds;                 // from the first packet to the last
    uint64_t packets;
    uint64_t payload;               // UDP payload bytes received
    uint64_t wire;                  // the bytes those packets took on the wire
    uint64_t written;               // bytes to the files
    bool spectra;                   // a take of spectra: `lost` and `lost_frames` are its
    uint64_t lost;                  // packets missing from the counter (spectra: datagrams from sequence)
    uint64_t lost_frames;           // and their frames (spectra: the spectra incomplete)
    uint64_t queued;                // blocks waiting to be split
    uint64_t socket_dropped;        // datagrams the kernel dropped at the socket: the summary's alone
    uint64_t ring_refills;          // times the receive area had no buffer free: the summary's alone
    bool playing;                   // a file plays: the four below are its
    double tx_seconds;              // from the first packet sent to the last
    uint64_t tx_packets;            // packets sent
    uint64_t tx_wire;               // the bytes they took on the wire
    uint64_t tx_waits;              // waits for the board's space

    Figures()
        : seconds(0), packets(0), payload(0), wire(0), written(0), spectra(false), lost(0), lost_frames(0), queued(0),
          socket_dropped(0), ring_refills(0), playing(false), tx_seconds(0), tx_packets(0), tx_wire(0), tx_waits(0)
    {
    }
};

// An error on standard error under the label Error, red on a terminal
// that shows colour unless `plain`: the tools' one style for an error, also
// when silent.
void error_line(const std::string &text, bool plain = false);

class Status {
  public:
    // `limit_seconds` the take's length (0: none), `link_mbit` the link's
    // speed (0: unknown); `plain` no colour and ASCII alone.
    Status(bool silent, bool plain, double limit_seconds, double link_mbit);

    // A line of the start or of the summary: `value` under `label` (an
    // empty label continues the one above); `warn` shows it as worth a
    // look (yellow).
    void line(const std::string &label, const std::string &value, bool warn = false);

    // An error (error_line()), as plain as the lines.
    void error(const std::string &text) const { error_line(text, plain_); }

    // The live lines, redrawn with the figures since the last call.
    void show(const Figures &now);

    // The end of the live lines: the bar left where the take ended (full
    // when it ran its whole length), then the summary's figures.
    void end(const Figures &total, bool complete);

    // The play's lines of the summary, after end(): what was sent, at
    // which rate, and what the stream did with it.
    void played(const PlayTotals &play);

  private:
    std::string paint(const std::string &text, const char *colour) const;
    std::string figure(const char *format, double value, const char *unit) const;
    std::string share(double mbit) const;
    std::string bar(double seconds) const;
    std::string fitted(const std::string *fields, int count) const;
    void labelled(const std::string &label, const std::string &value, const char *colour);

    bool silent_, terminal_, colour_, plain_;
    double limit_, link_mbit_;
    int rows_;                      // the live lines drawn: 0 before the first
    Figures last_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_DISPLAY_STATUS_H__ */
