/*
 * main.cc: records ZeSDR's samples, the IQ stream's or the downmixers'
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
 * The program's entry, which exports nothing: the command line and the
 * settings file read, Ctrl-C and SIGTERM turned into a stop the recorder
 * and the server's client heed, the Recorder run. A settings file that is
 * refused, or an option of [server] (-d, -k, --fingerprint) given without
 * it, ends the program with its reason and exit status 2, before a socket
 * or a file is opened. The packets
 * of the IQ stream (type 1, slot 1), of the downmixers (type 4, slot 2) or
 * of the spectrum engine (type 3, slot 3)
 * received on a UDP port: each stream's samples written as 16-bit I and
 * Q, into a file of its own or all into one, or each spectrum as a record
 * of one file, nothing analysed. With [server] the radio is set up
 * through the radio server first, the login's key read before anything
 * else, and taken down again at the end (app/server_take.h); with [play]
 * a file is played on the transmitter beside the take, or alone
 * (app/player.h), the file checked before a socket is opened.
 */

#include <atomic>
#include <csignal>
#include <cstdio>
#include <exception>
#include <memory>
#include <stdexcept>
#include <string>

#include "app/recorder.h"
#include "app/server_take.h"
#include "cli/options.h"
#include "display/status.h"
#include "server/auth/login.h"
#include "server/session/session.h"
#include "server/radio/bands.h"
#include "settings/merge.h"
#include "settings/reader.h"
#include "settings/value.h"

static std::atomic<bool> stop(false);

static void interrupted(int) { stop = true; }

// Throws, naming the first option of [server] that `line` gives, whatever
// its value, for settings without [server].
static void refuse_server_options(const record::CommandLine &line)
{
    if (!line.server_options.empty())
        throw std::runtime_error(line.server_options.front() + " needs [server] in a settings file: without it "
                                 "no server is used");
}

int main(int argc, char **argv)
{
    // The command line; a mistake there has ended the program already.
    const record::CommandLine line = record::CommandLine::parse(argc, argv);

    // --list-presets: the bands of every layer, the files' among them, as
    // JSON on standard output (ARCH-120).
    if (line.list_presets) {
        try {
            toml::table files = record::read_settings_files(line.configs);
            try {
                record::check_tables(files);
            } catch (const record::Refused &refused) {
                throw std::runtime_error(refused.located(line.configs.back()));
            }
            toml::table *band = files.get_as<toml::table>("band");
            fputs(record::Bands::load(band ? std::move(*band) : toml::table()).listing().c_str(), stdout);
            return 0;
        } catch (const std::exception &e) {
            record::error_line(e.what(), line.plain);
            return 2;
        }
    }

    // The take: its settings and the login's key read, the recorder's
    // socket opened, the radio set up through the server where the file
    // asks for it, the take recorded, the radio taken down; an error of any
    // named with exit status 2, a stop before the take with 1; each error
    // under the label Error, without colour with --plain or once [take]
    // plain is read.
    std::signal(SIGINT, interrupted);
    std::signal(SIGTERM, interrupted);
    bool plain = line.plain;
    try {
        // The command line's values in place of the files' (ARCH-121); those
        // of [server] refused without it.
        record::Settings settings = record::read_settings(line.configs);
        settings.take.silent = settings.take.silent || line.silent;
        settings.take.plain = plain = settings.take.plain || line.plain;
        if (!settings.server.given)
            refuse_server_options(line);
        settings.key = line.key;
        if (!line.prefix.empty())
            settings.take.out = line.prefix;
        if (!line.device.empty()) {
            settings.server.device = line.device;
            settings.server.device_from = record::kDeviceFrom;
        }
        if (!line.fingerprint.empty())
            settings.server.fingerprint = line.fingerprint;
        std::unique_ptr<record::Login> login;
        if (settings.server.given)
            login.reset(new record::Login(settings.server, settings.key));
        record::Recorder recorder(settings);
        std::unique_ptr<record::ServerTake> server;
        if (login)
            server.reset(new record::ServerTake(settings, *login, recorder, stop));
        int status = recorder.run(stop);
        if (server) {
            try {
                server->end();
            } catch (const std::exception &e) {
                record::error_line(e.what(), plain);
                status = 2;
            }
        }
        return status;
    } catch (const record::Stopped &) {
        record::error_line("stopped before the take began", plain);
        return 1;
    } catch (const std::exception &e) {
        record::error_line(e.what(), plain);
        return 2;
    }
}
