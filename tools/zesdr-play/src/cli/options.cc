/*
 * options.cc: the command line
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

#include "cli/options.h"

#include <getopt.h>

#include <cstdio>
#include <cstdlib>
#include <sstream>
#include <stdexcept>
#include <string>

#include "display/status.h"
#include "server/auth/pins.h"
#include "server/transport/address.h"
#include "settings/merge.h"
#include "util/common.h"
#include "util/config.h"
#include "zesdr_constants.h"

namespace record {

// getopt_long's options: a leading ':' tells a value missing from an
// option it does not know.
const char kShortOptions[] = ":c:k:p:d:h";
const int kListPresets = 256;       // --list-presets, which has no short form
const int kFingerprint = 257;       // --fingerprint, which has none either
const int kSilent = 258;            // --silent, nor this
const int kPlain = 259;             // --plain, nor this
const struct option kLongOptions[] = {
    {"config", required_argument, nullptr, 'c'},
    {"key", required_argument, nullptr, 'k'},
    {"prefix", required_argument, nullptr, 'p'},
    {"device", required_argument, nullptr, 'd'},
    {"fingerprint", required_argument, nullptr, kFingerprint},
    {"silent", no_argument, nullptr, kSilent},
    {"plain", no_argument, nullptr, kPlain},
    {"list-presets", no_argument, nullptr, kListPresets},
    {"help", no_argument, nullptr, 'h'},
    {nullptr, 0, nullptr, 0},
};

// The usage's lines, which a mistake shows, and the help text after them.
static const char kSynopsis[] =
    "usage: zesdr-play -c FILE [-c FILE...] [-p PREFIX] [-d ADDRESS] [-k KEYFILE]\n"
    "                  [--fingerprint FINGERPRINT] [--silent] [--plain]\n"
    "       zesdr-play --list-presets [-c FILE...]\n"
    "       zesdr-play -h\n";

// The help text, the keys' defaults and the warning's threshold taken from
// config.h, so that it says what the tool does.
static std::string usage()
{
    std::ostringstream text;
    text << kSynopsis <<
    "\n"
    "Records ZeSDR's samples or spectra as they come on a UDP port: the IQ stream's\n"
    "channels (slot 1), the downmixers' streams (slot 2) or the spectrum engine's\n"
    "spectra (slot 3), told apart by their packets. Each stream of samples into a\n"
    "file of its own, PREFIX-NAME.sc16 (NAME rx1, rx2 or the downmixer's number), or\n"
    "all into PREFIX.sc16 (multiplex); the spectra into PREFIX.spectra, a record\n"
    "each; PREFIX.json beside. With [server] it sets the radio up through the radio\n"
    "server first, the slot pointed at its own port, and takes it down at the end;\n"
    "with [play] it plays a file on the transmitter, alone or while it records the\n"
    "IQ stream in full duplex. The take is set by the settings files, TOML, which\n"
    "zesdr reads too: their [band.NAME] tables name bands, and [waterfall] the\n"
    "signals a take of spectra, or of the downmixers it sets up, records for the\n"
    "waterfall.\n"
    "\n"
    "  -c, --config FILE   a settings file (one at least); repeatable, a later file\n"
    "                      replacing what an earlier one set; a name without a /\n"
    "                      that names no file is the shipped take of that name\n"
    "                      (-c spectrumengine-gnss.toml), in share/zesdr beside\n"
    "                      the tool's bin\n"
    "  -p, --prefix PREFIX the files' prefix in place of [take] out\n"
    "  -d, --device ADDRESS\n"
    "                      the board in place of [server] device: HOST or HOST:PORT;\n"
    "                      refused without [server]\n"
    "  -k, --key KEYFILE   the login's OpenSSH Ed25519 key in place of [server]'s\n"
    "                      key or token; refused without [server]\n"
    "  --fingerprint FINGERPRINT\n"
    "                      the certificate's SHA-256 a board not pinned yet is pinned\n"
    "                      by, in place of [server] fingerprint; never overrides a pin,\n"
    "                      and one that is not the board's is refused, pinned or not;\n"
    "                      refused without [server]\n"
    "  --silent            [take] silent: errors alone on standard error\n"
    "  --plain             [take] plain: no colour, ASCII alone\n"
    "  --list-presets      the named bands, with the files' among them, as JSON\n"
    "  -h, --help          this text\n"
    "\n"
    "[take]\n"
    "  port = PORT         the UDP port the slot sends to, 1 to " << kPortMax << " (needed\n"
    "                      without [server]; with it the system's choice)\n"
    "  bind = \"ADDRESS\"    this computer's address to receive on (\"" << kDefaultBind << "\")\n"
    "  out = \"PREFIX\"      the files' prefix (\"" << kDefaultDirectory << "<date>-<time>\")\n"
    "  seconds = S         the take's length, with a progress bar (0: until Ctrl-C)\n"
    "  idle = S            end after this long without a packet (" << kDefaultIdleSeconds << "; 0: never)\n"
    "  mbit = M            the link's speed in Mbit/s (100, 1000, 2500, ...): the rate\n"
    "                      on the wire shown with its share of it\n"
    "  silent = true       no live figures, no progress bar, no summary: errors alone\n"
    "  plain = true        no colour, ASCII alone, even on a terminal that has colour\n"
    "[record]\n"
    "  rate = R            the receive sample rate in Hz, 61.44e6 (needed for samples:\n"
    "                      the packets do not carry it; for spectra, a bin's width);\n"
    "                      [radio] rate by default\n"
    "  buffer = MIB        the socket's receive buffer (" << kDefaultSocketMiB << "); a warning under "
         << kWarnSocketMiB << "\n"
    "  ring = MIB          io_uring's receive area, " << kSlotBytes / kKiB << " KiB a datagram (" << kDefaultRingMiB
         << ")\n"
    "  file_buffer = MIB   each file's write buffer (" << kDefaultFileBufferMiB << ")\n"
    "  common_rate = true  samples alone, as the next three: every stream at the\n"
    "                      highest rate among them, the slower ones interpolated\n"
    "  multiplex = true    all streams in one file, interleaved, at a common rate\n"
    "  sigmf = true        beside each data file its SigMF metadata (.sigmf-meta)\n"
    "  frequency = { NAME = HZ, ... }\n"
    "                      a stream's centre in Hz, for SigMF; NAME rx1, rx2, or\n"
    "                      without [downmix.NAME] a downmixer's number\n"
    "  source = \"SOURCE\"   with [server]: what the server starts, \"" << kSourceIq << "\" (the default),\n"
    "                      \"" << kSourceDownmix << "\" ([downmix.NAME]) or \"" << kSourceSpectrum << "\" ([spectrum])\n"
    "  channels = C        the IQ stream's channels, a bit each, 1 to 3 (the mode's)\n"
    "[server]\n"
    "                      the radio server, through which the radio is set up\n"
    "  device = \"HOST\"     HOST or HOST:PORT (else " << ZESDR_ADDRESS_VARIABLE << ", else "
         << ZESDR_DEFAULT_ADDRESS << ")\n"
    "  key = \"FILE\"        the login's OpenSSH Ed25519 key (~/.ssh/id_ed25519)\n"
    "  token = \"TOKEN\"     a token in place of a key: \"${ZESDR_TOKEN}\", never in the file\n"
    "  fingerprint = \"HEX\" the certificate's SHA-256, for the board's first pin\n"
    "[radio]\n"
    "                      the chip set up anew (init, tune), then its settings\n"
    "  mode = \"MODE\"       \"" << kMode2r2t << "\" (the default) or \"" << kMode1r1t << "\"\n"
    "  rate = R            the receive sample rate in Hz\n"
    "  rx = { ... }        receive: lo, bandwidth in Hz, gain in dB (one, or one per\n"
    "                      channel), and in 1r1t channel (1 or 2)\n"
    "  tx = { ... }        transmit: the same keys\n"
    "[play]\n"
    "                      with [server]: a file played on the transmitter\n"
    "  file = \"FILE\"       a 16-bit WAV, I and Q per channel, or a recording's .sc16\n"
    "                      beside its .json (needed)\n"
    "  channels = C        transmit's channels, a bit each, 1 to 3 (the mode's)\n"
    "  lead = S            seconds ahead of the board's counter (" << kDefaultPlayLead << ")\n"
    "  repeat = N          times the file is played (" << kDefaultPlayRepeat << "; 0: until the take ends)\n"
    "[downmix.NAME]\n"
    "                      with source = \"" << kSourceDownmix << "\": a table per downmixer, NAME\n"
    "                      lower-case words or digits joined by -, not rx1, rx2 or\n"
    "                      a number; all five needed\n"
    "  downmixer = N       the downmixer, 0 to 3, one table each\n"
    "  text = \"TEXT\"       what its band is, recorded into PREFIX.json\n"
    "  channel = \"rx1\"     \"rx1\" or \"rx2\"\n"
    "  offset = HZ         its band's centre from the receive LO\n"
    "  decimation = D      4, 8, 16 or 32\n"
    "[spectrum]\n"
    "                      with source = \"" << kSourceSpectrum << "\": the scan, a preset or ranges\n"
    "  preset = \"NAME\"     a named band (--list-presets)\n"
    "  ranges = [[START, STOP], ...]\n"
    "                      ranges in Hz to watch, each a block of bands\n"
    "  dwell = N           samples a band (one frame after the delay)\n"
    "  delay = N           samples left out after each hop (" << kDefaultSpectrumDelay << ")\n"
    "  scan_wait = N       samples between scans (0)\n"
    "[waterfall]\n"
    "                      the signals the waterfall draws, recorded into PREFIX.json\n"
    "                      of a take of spectra or of the downmixers the tool set up\n"
    "  signals = [{ group = \"G\", name = \"N\", centre = HZ, half_width = HZ }, ...]\n"
    "\n"
    "A string may hold ${NAME}, the environment's variable, and $$ for a $.\n";
    return text.str();
}

// A mistake on the command line: the usage's lines, where the help is
// found, and the mistake last, under Error, so that it stays in view;
// without colour when `plain`.
[[noreturn]] static void usage_error(const std::string &message, bool plain)
{
    fprintf(stderr, "%szesdr-play -h shows the options and the settings files' keys.\n", kSynopsis);
    error_line(message, plain);
    exit(2);
}

// `message` kept in `mistake` where none is kept yet: the first is told.
static void note(std::string *mistake, const std::string &message)
{
    if (mistake->empty())
        *mistake = message;
}

CommandLine CommandLine::parse(int argc, char **argv)
{
    // The options, each in its place; getopt_long's own messages off. The
    // first mistake is kept and told once every option is read, so that a
    // --plain after it still holds; a mistake among the options wins over
    // -h, wherever each stands.
    CommandLine line;
    std::string mistake;
    bool help = false;
    opterr = 0;
    int option;
    while ((option = getopt_long(argc, argv, kShortOptions, kLongOptions, nullptr)) != -1) {
        switch (option) {
        case 'c':
            line.configs.push_back(settings_file(optarg));
            break;
        case kListPresets:
            line.list_presets = true;
            break;
        case 'k':
            line.key = optarg;
            line.server_options.push_back("-k");
            break;
        case 'p':
            line.prefix = optarg;
            break;
        case 'd':
            line.device = optarg;
            line.server_options.push_back(kDeviceFrom);
            try {
                board_address(line.device, kDeviceFrom);
            } catch (const std::invalid_argument &e) {
                note(&mistake, e.what());
            }
            break;
        case kFingerprint:
            line.fingerprint = optarg;
            line.server_options.push_back("--fingerprint");
            if (!is_fingerprint(line.fingerprint))
                note(&mistake, "--fingerprint takes the certificate's SHA-256, " +
                     std::to_string(ZESDR_FINGERPRINT_DIGITS) + " hex digits, as the board's console prints it");
            break;
        case kSilent:
            line.silent = true;
            break;
        case kPlain:
            line.plain = true;
            break;
        case 'h':
            help = true;
            break;
        case ':':
            note(&mistake, std::string(argv[optind - 1]) + " needs a value");
            break;
        default:
            // A short option by its letter, also inside a cluster (-xv); a
            // long one, whose optopt is 0, by its word.
            note(&mistake, "no option " + (optopt ? std::string("-") + char(optopt) : std::string(argv[optind - 1])));
        }
    }

    // A mistake among the options, then the help.
    if (!mistake.empty())
        usage_error(mistake, line.plain);
    if (help) {
        fputs(usage().c_str(), stdout);
        exit(0);
    }

    // Nothing beside the options, and a settings file named for a take.
    if (optind < argc)
        note(&mistake, "no argument but the options: " + std::string(argv[optind]));
    if (line.configs.empty() && !line.list_presets)
        note(&mistake, "-c FILE is needed: a settings file");
    if (!mistake.empty())
        usage_error(mistake, line.plain);
    return line;
}

}  // namespace record
