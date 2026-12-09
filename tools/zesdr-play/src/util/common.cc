/*
 * common.cc: what more than one module of the recorder uses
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

#include "util/common.h"

#include <pwd.h>
#include <sys/stat.h>
#include <unistd.h>

#include <cerrno>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <ctime>
#include <filesystem>
#include <stdexcept>

#include "zesdr_constants.h"

namespace record {

std::string size_text(size_t bytes)
{
    return bytes < kMiB ? std::to_string(bytes / kKiB) + " KiB" : std::to_string(bytes / kMiB) + " MiB";
}

uint64_t wire_bytes(size_t payload)
{
    size_t frame = kEthernetHeader + kIpv4Header + kUdpHeader + payload + kFrameCheck;
    if (frame < kMinFrame)
        frame = kMinFrame;
    return frame + kPreamble + kInterframeGap;
}

void system_error(const std::string &what)
{
    throw std::runtime_error(what + ": " + strerror(errno));
}

bool file_exists(const std::string &path)
{
    struct stat s;
    return stat(path.c_str(), &s) == 0;
}

void MadeDirectories::make_parents(const std::string &path)
{
    for (size_t at = path.find('/', 1); at != std::string::npos; at = path.find('/', at + 1)) {
        const std::string directory = path.substr(0, at);
        if (mkdir(directory.c_str(), 0755) == 0)    // an existing one is no error, and not ours
            made_.push_back(directory);
    }
}

MadeDirectories::~MadeDirectories()
{
    // The deepest first; one that holds a file of the take stays.
    for (auto d = made_.rbegin(); d != made_.rend(); ++d)
        rmdir(d->c_str());
}

std::string home_directory()
{
    const char *home = getenv("HOME");
    if (home && *home)
        return home;
    const passwd *user = getpwuid(getuid());
    if (!user || !user->pw_dir)
        throw std::runtime_error("no home directory: HOME is not set, and the user has none");
    return user->pw_dir;
}

std::string expand_home(const std::string &path)
{
    if (path == "~" || path.compare(0, 2, "~/") == 0)
        return home_directory() + path.substr(1);
    return path;
}

std::string shipped_directory()
{
    const std::filesystem::path binary = std::filesystem::read_symlink("/proc/self/exe");
    return (binary.parent_path().parent_path() / ZESDR_SHARE_DIRECTORY).string();
}

std::string iso_time_local(const timespec &when)
{
    tm local;
    localtime_r(&when.tv_sec, &local);
    char date[32], zone[8], out[64];
    strftime(date, sizeof date, "%Y-%m-%dT%H:%M:%S", &local);
    strftime(zone, sizeof zone, "%z", &local);      // +0400
    snprintf(out, sizeof out, "%s.%03ld%.3s:%.2s", date, when.tv_nsec / 1000000, zone, zone + 3);
    return out;
}

std::string iso_time_utc(const timespec &when)
{
    tm utc;
    gmtime_r(&when.tv_sec, &utc);
    char date[32], out[64];
    strftime(date, sizeof date, "%Y-%m-%dT%H:%M:%S", &utc);
    snprintf(out, sizeof out, "%s.%03ldZ", date, when.tv_nsec / 1000000);
    return out;
}

std::string file_stamp_now()
{
    const time_t now = time(nullptr);
    tm local;
    localtime_r(&now, &local);
    char out[32];
    strftime(out, sizeof out, "%Y%m%d-%H%M%S", &local);
    return out;
}

std::string minutes_seconds(double seconds)
{
    const long s = static_cast<long>(seconds);
    char out[32];
    snprintf(out, sizeof out, "%ld:%02ld", s / 60, s % 60);
    return out;
}

}  // namespace record
