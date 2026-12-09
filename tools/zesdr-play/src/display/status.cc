/*
 * status.cc: what the recorder shows: its start, the live figures, the summary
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
 */

#include "display/status.h"

#include <sys/ioctl.h>
#include <unistd.h>

#include <algorithm>
#include <cstdio>
#include <vector>
#include <cstdlib>
#include <cstring>

#include "util/common.h"
#include "util/config.h"

namespace record {

// Colours and the terminal's controls.
static const char kBold[] = "\033[1m", kDim[] = "\033[90m", kCyan[] = "\033[36m", kGreen[] = "\033[1;32m",
                  kRed[] = "\033[1;31m", kYellow[] = "\033[1;33m", kPlain[] = "\033[0m";
// The cursor moved by escape sequences, never by a carriage return (a
// terminal set to OCRNL turns that into a new line): to the start of this
// line, this line cleared; and up() to the start of a line above.
static const char kLineStart[] = "\033[G", kClearLine[] = "\033[2K";

// The bar's cells: with colour full, eighths, a track; plain # and -.
static const char kFull[] = "\u2588", kTrack[] = "\u2591";
static const char *const kEighths[] = {"", "\u258f", "\u258e", "\u258d", "\u258c", "\u258b", "\u258a", "\u2589"};

static const int kLabelWidth = 11;
static const char kErrorLabel[] = "Error";

// To the start of the line `n` lines above, or of this one for 0.
static std::string up(int n)
{
    return n > 0 ? "\033[" + std::to_string(n) + "F" : kLineStart;
}

// A terminal that shows colour: not TERM=dumb, no NO_COLOR (no-color.org).
static bool has_colour(bool terminal)
{
    const char *term = getenv("TERM");
    return terminal && !getenv("NO_COLOR") && term && strcmp(term, "dumb") != 0;
}

Status::Status(bool silent, bool plain, double limit_seconds, double link_mbit)
    : silent_(silent), terminal_(isatty(STDERR_FILENO)), colour_(!plain && has_colour(terminal_)), plain_(plain),
      limit_(limit_seconds), link_mbit_(link_mbit), rows_(0), last_()
{
}

std::string Status::paint(const std::string &text, const char *colour) const
{
    return colour_ ? colour + text + kPlain : text;
}

// A number in bold, its unit dim: "  868.1 Mbit/s".
std::string Status::figure(const char *format, double value, const char *unit) const
{
    char number[32];
    snprintf(number, sizeof number, format, value);
    return paint(number, kBold) + " " + paint(unit, kDim);
}

// The characters `text` takes on the screen: its colours left out, each
// UTF-8 sequence one.
static size_t visible(const std::string &text)
{
    size_t n = 0;
    for (size_t i = 0; i < text.size(); ++i) {
        if (text[i] == '\033') {
            while (i < text.size() && text[i] != 'm')
                ++i;
        } else if ((text[i] & 0xc0) != 0x80) {
            ++n;
        }
    }
    return n;
}

// The terminal's width, 80 when it does not tell.
static size_t columns()
{
    winsize w;
    return ioctl(STDERR_FILENO, TIOCGWINSZ, &w) == 0 && w.ws_col ? w.ws_col : 80;
}

// " (86.8 %)" of the link, when its speed is known.
std::string Status::share(double mbit) const
{
    if (link_mbit_ <= 0)
        return "";
    char text[32];
    snprintf(text, sizeof text, " (%.1f %%)", 100 * mbit / link_mbit_);
    return paint(text, kCyan);
}

std::string Status::bar(double seconds) const
{
    const double part = std::min(1.0, seconds / limit_);
    const int eighths = static_cast<int>(part * kBarWidth * 8);
    int cells = eighths / 8;
    std::string out;
    if (plain_ || !colour_) {
        out = "  [" + std::string(cells, '#') + std::string(kBarWidth - cells, '-') + "]";
    } else {
        out = std::string("  ") + kCyan;
        for (int i = 0; i < cells; ++i)
            out += kFull;
        if (cells < kBarWidth && eighths % 8) {
            out += kEighths[eighths % 8];
            ++cells;
        }
        out += kDim;
        for (; cells < kBarWidth; ++cells)
            out += kTrack;
        out += kPlain;
    }
    char tail[96];
    snprintf(tail, sizeof tail, "%4.0f %%", part * 100);
    out += " " + paint(tail, kBold) + "  " + minutes_seconds(seconds) + paint(" of ", kDim) + minutes_seconds(limit_);
    if (part < 1)
        out += paint("  " + minutes_seconds(limit_ - seconds) + " left", kDim);
    return out;
}

// The label padded to its column, as every label is.
static std::string padded(const std::string &label)
{
    char text[32];
    snprintf(text, sizeof text, "%-*s", kLabelWidth, label.c_str());
    return text;
}

void error_line(const std::string &text, bool plain)
{
    // The word painted and then padded, as the Python tools write it.
    const std::string label = padded(kErrorLabel);
    const size_t word = strlen(kErrorLabel);
    const bool colour = !plain && has_colour(isatty(STDERR_FILENO));
    const std::string shown = colour ? kRed + label.substr(0, word) + kPlain + label.substr(word) : label;
    fprintf(stderr, "%s %s\n", shown.c_str(), text.c_str());
}

void Status::labelled(const std::string &label, const std::string &value, const char *colour)
{
    fprintf(stderr, "%s %s\n", paint(padded(label), kCyan).c_str(), paint(value, colour).c_str());
}

void Status::line(const std::string &label, const std::string &value, bool warn)
{
    if (!silent_)
        labelled(label, value, warn ? kYellow : kBold);
}

// As many of the `count` fields, most important first, as the terminal's
// width takes, so that the line never wraps (a wrapped line would break
// the redraw).
std::string Status::fitted(const std::string *fields, int count) const
{
    const std::string dot = paint(plain_ || !colour_ ? " | " : " \u00b7 ", kDim);
    const size_t width = columns() - 1;
    std::string line = " ";
    for (int i = 0; i < count; ++i) {
        const std::string next = (i ? dot : std::string()) + fields[i];
        if (visible(line) + visible(next) > width)
            break;
        line += next;
    }
    return line;
}

void Status::show(const Figures &now)
{
    if (silent_ || !terminal_)
        return;
    const double dt = now.seconds - last_.seconds;
    const double packets = double(now.packets - last_.packets);
    const double mbit = dt > 0 ? (now.wire - last_.wire) * 8.0 / dt / 1e6 : 0.0;
    // Receive's fields.
    std::string fields[6];
    fields[0] = figure("%6.1f", mbit, "Mbit/s wire") + share(mbit);
    fields[1] = figure("%6.0f", dt > 0 ? packets / dt : 0.0, "pkt/s");
    char count[32];
    snprintf(count, sizeof count, "%llu", static_cast<unsigned long long>(now.lost));
    fields[2] = paint("lost ", kDim) + paint(count, now.lost ? kRed : kGreen);
    fields[3] = figure("%6.1f", dt > 0 ? (now.written - last_.written) / dt / kMiB : 0.0, "MiB/s to disk");
    fields[4] = figure("%5.0f", packets ? (now.payload - last_.payload) / packets : 0.0, "B");
    snprintf(count, sizeof count, "%llu", static_cast<unsigned long long>(now.queued));
    fields[5] = paint("queue ", kDim) + paint(count, now.queued > 1 ? kYellow : kBold);
    std::vector<std::string> rows(1, fitted(fields, 6));

    // Transmit's, while a file plays: its rate on the wire, the packets a
    // second, the waits for space.
    if (now.playing) {
        const double tx_dt = now.tx_seconds - last_.tx_seconds;
        const double tx_mbit = tx_dt > 0 ? (now.tx_wire - last_.tx_wire) * 8.0 / tx_dt / 1e6 : 0.0;
        std::string tx[3];
        tx[0] = paint("tx ", kDim) + figure("%6.1f", tx_mbit, "Mbit/s wire") + share(tx_mbit);
        tx[1] = figure("%6.0f", tx_dt > 0 ? (now.tx_packets - last_.tx_packets) / tx_dt : 0.0, "pkt/s");
        snprintf(count, sizeof count, "%llu", static_cast<unsigned long long>(now.tx_waits));
        tx[2] = paint("waits ", kDim) + paint(count, kBold);
        rows.push_back(fitted(tx, 3));
    }
    if (limit_ > 0)
        rows.push_back(bar(now.seconds));

    // Drawn over the rows before, each cleared first.
    std::string out = rows_ ? up(rows_ - 1) : std::string();
    for (size_t i = 0; i < rows.size(); ++i)
        out += (i ? "\n" : "") + std::string(kClearLine) + rows[i];
    fputs(out.c_str(), stderr);
    fflush(stderr);
    rows_ = static_cast<int>(rows.size());
    if (dt > 0)
        last_ = now;
}

void Status::end(const Figures &total, bool complete)
{
    if (silent_)
        return;
    // The live rows: the bar in the first one's place, where there is one,
    // the others cleared, the summary from the first cleared on.
    if (rows_) {
        std::string out = up(rows_ - 1);
        int cleared = rows_;
        if (limit_ > 0) {
            out += kClearLine + bar(complete ? limit_ : total.seconds) + "\n";
            --cleared;
        }
        for (int i = 0; i < cleared; ++i)
            out += (i ? "\n" : "") + std::string(kClearLine);
        out += cleared > 1 ? up(cleared - 1) : std::string();
        fputs(out.c_str(), stderr);
    }
    const double s = total.seconds;
    const double mbit = s > 0 ? total.wire * 8.0 / s / 1e6 : 0.0;
    char text[160];
    snprintf(text, sizeof text, "%.1f s, %llu packets, %.0f a second", s,
             static_cast<unsigned long long>(total.packets), s > 0 ? total.packets / s : 0.0);
    labelled("Take", text, kBold);
    if (link_mbit_ > 0)
        snprintf(text, sizeof text, "%.1f Mbit/s on the wire, %.1f %% of %.0f Mbit/s", mbit, 100 * mbit / link_mbit_,
                 link_mbit_);
    else
        snprintf(text, sizeof text, "%.1f Mbit/s on the wire", mbit);
    labelled("Rate", text, kBold);
    snprintf(text, sizeof text, "%.1f MiB", total.payload / double(kMiB));
    labelled("Received", text, kBold);
    snprintf(text, sizeof text, "%.1f MiB", total.written / double(kMiB));
    labelled("Written", text, kBold);
    // The losses: the counter's gaps, then the receive's own (the ring's
    // refills lose nothing by themselves, and colour nothing).
    snprintf(text, sizeof text, total.spectra
                 ? "%llu datagrams, %llu spectra incomplete, %llu dropped at the socket, %llu ring refills"
                 : "%llu packets, %llu frames, %llu dropped at the socket, %llu ring refills",
             static_cast<unsigned long long>(total.lost), static_cast<unsigned long long>(total.lost_frames),
             static_cast<unsigned long long>(total.socket_dropped),
             static_cast<unsigned long long>(total.ring_refills));
    labelled("Lost", text, total.lost || total.lost_frames || total.socket_dropped ? kRed : kGreen);
}

void Status::played(const PlayTotals &play)
{
    if (silent_)
        return;
    // What was sent, at which rate on the wire and its share of the link.
    const double mbit = play.seconds > 0 ? play.wire * 8.0 / play.seconds / 1e6 : 0.0;
    char share[64] = "";
    if (link_mbit_ > 0)
        snprintf(share, sizeof share, ", %.1f %% of %.0f Mbit/s", 100 * mbit / link_mbit_, link_mbit_);
    char text[200];
    snprintf(text, sizeof text, "%llu sets in %llu packets, %.1f s, %.1f Mbit/s on the wire%s, %llu waits for space",
             static_cast<unsigned long long>(play.sets), static_cast<unsigned long long>(play.packets), play.seconds,
             mbit, share, static_cast<unsigned long long>(play.waits));
    labelled("Played", text, kBold);

    // What the stream did with the packets, red for a packet lost.
    if (!play.counted) {
        labelled("Stream", "its counts were not read", kYellow);
        return;
    }
    snprintf(text, sizeof text,
             "%llu packets played, %llu late, %llu overflowing, %llu refused, %llu flushed, %llu lost on the way",
             static_cast<unsigned long long>(play.played), static_cast<unsigned long long>(play.late),
             static_cast<unsigned long long>(play.overflowing), static_cast<unsigned long long>(play.refused),
             static_cast<unsigned long long>(play.flushed), static_cast<unsigned long long>(play.lost()));
    labelled("Stream", text, play.late || play.overflowing || play.refused || play.lost() ? kRed : kGreen);
}

}  // namespace record
