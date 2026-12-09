/*
 * options.h: the command line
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
 * The command line: the settings files (-c), a name without a / that names
 * no file being the shipped directory's file of that name
 * (settings/merge.h); in place of the files' values the login's key (-k),
 * the files' prefix (-p), the board (-d), the fingerprint a board not
 * pinned yet is pinned by (--fingerprint), and [take]'s silent (--silent)
 * and plain (--plain); the bands listed (--list-presets); the usage (-h);
 * and nothing else: the take is set by the files (settings/reader.h).
 * parse() exits with the help on --help, and on a mistake (a board's
 * address or a fingerprint of no form among them) with the usage's lines
 * and the mistake under Error, plain with --plain; a mistake among the
 * options wins over --help.
 */

#ifndef __ZESDR_PLAY_CLI_OPTIONS_H__
#define __ZESDR_PLAY_CLI_OPTIONS_H__

#include <string>
#include <vector>

namespace record {

// How a failure names the board's address the command line gave.
const char kDeviceFrom[] = "-d";

struct CommandLine {
    std::vector<std::string> configs;   // the settings files, in their order
    std::string key;                // the login's key file; "": the file's
    std::string prefix;             // the files' prefix; "": [take] out
    std::string device;             // the board, HOST or HOST:PORT; "": [server] device
    std::string fingerprint;        // the certificate's SHA-256 to pin by; "": [server] fingerprint
    std::vector<std::string> server_options;    // -d, -k and --fingerprint as given, in order
    bool silent = false;            // --silent: [take] silent; false: the files'
    bool plain = false;             // --plain: [take] plain; false: the files'
    bool list_presets = false;      // --list-presets: the bands listed, and the end

    // The command line of `argc` words `argv`; exits with the help on
    // standard output for -h with status 0, else with the usage's lines
    // and the mistake on standard error with 2.
    static CommandLine parse(int argc, char **argv);
};

}  // namespace record

#endif /* __ZESDR_PLAY_CLI_OPTIONS_H__ */
