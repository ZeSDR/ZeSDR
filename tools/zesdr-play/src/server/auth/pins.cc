/*
 * pins.cc: the board's certificate pinned by its SHA-256 (ARCH-110)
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

#include "server/auth/pins.h"
#include "zesdr_constants.h"

#include <fcntl.h>
#include <sys/stat.h>
#include <unistd.h>

#include <algorithm>
#include <cctype>
#include <cerrno>
#include <cstdio>
#include <sstream>
#include <stdexcept>
#include <vector>

#include "util/common.h"

namespace record {

// The modes of the file of pins (the shared constants' ZESDR_PINS_FILE in
// ZESDR_CONFIG_DIRECTORY, below the home directory) and of its directory,
// where they are made.
const mode_t kPinsMode = 0644;
const mode_t kPinsDirectoryMode = 0700;
const mode_t kPinsParentMode = 0755;
// The largest file of pins read: a line is some 90 bytes.
const size_t kPinsFileMax = size_t(1) << 20;
// How a user checks a fingerprint, as the Python library says it.
const char kPinHint[] = "check it against the board's console, or over SSH: "
                        "ssh zesdr@BOARD sudo zesdr-credential fingerprint";

std::string known_boards()
{
    return home_directory() + "/" + ZESDR_CONFIG_DIRECTORY + "/" + ZESDR_PINS_FILE;
}

std::string pin_name(const std::string &host, uint16_t port)
{
    std::string lower = host;
    std::transform(lower.begin(), lower.end(), lower.begin(), [](unsigned char c) { return std::tolower(c); });
    return (lower.find(':') != std::string::npos ? "[" + lower + "]" : lower) + ":" + std::to_string(port);
}

// Whether `text` is a fingerprint as the file holds it: 64 lower-case hex
// digits.
static bool is_pin(const std::string &text)
{
    return text.size() == ZESDR_FINGERPRINT_DIGITS &&
           std::all_of(text.begin(), text.end(), [](char c) { return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f'); });
}

// The file `path`'s text; "" for none. Throws for one that cannot be
// read, or one larger than kPinsFileMax.
static std::string read_text(const std::string &path)
{
    FILE *file = fopen(path.c_str(), "re");
    if (!file) {
        if (errno == ENOENT)
            return "";
        system_error("the pins' file " + path + " cannot be read");
    }
    std::string text;
    char chunk[4096];
    size_t got;
    while (text.size() <= kPinsFileMax && (got = fread(chunk, 1, sizeof chunk, file)) > 0)
        text.append(chunk, got);
    const bool failed = ferror(file);
    const int error = errno;
    fclose(file);
    errno = error;
    if (failed)
        system_error("the pins' file " + path + " cannot be read");
    if (text.size() > kPinsFileMax)
        throw std::runtime_error("the pins' file " + path + " is larger than " + std::to_string(kPinsFileMax >> 10) +
                                 " KiB: no file of pins is");
    return text;
}

// The pin of `name` in the file `path`; "" for none, or no file.
static std::string read_pin(const std::string &path, const std::string &name)
{
    // The first line that names the board, comments skipped.
    std::istringstream file(read_text(path));
    std::string line;
    for (unsigned number = 1; std::getline(file, line); ++number) {
        std::istringstream words(line);
        std::vector<std::string> word;
        for (std::string w; words >> w;)
            word.push_back(w);
        if (line.compare(0, 1, "#") == 0 || word.empty() || word[0] != name)
            continue;
        if (word.size() != 2 || !is_pin(word[1]))
            throw std::runtime_error(path + ", line " + std::to_string(number) +
                                     ", is damaged: mend it, or delete it to pin " + name + " again");
        return word[1];
    }
    return "";
}

// The directories of the file `path` made where missing, its own
// kPinsDirectoryMode.
static void make_directories(const std::string &path)
{
    const size_t last = path.rfind('/');
    for (size_t at = path.find('/', 1); at != std::string::npos && at <= last; at = path.find('/', at + 1))
        if (mkdir(path.substr(0, at).c_str(), at == last ? kPinsDirectoryMode : kPinsParentMode) < 0 && errno != EEXIST)
            system_error("the pins' directory " + path.substr(0, at));
}

// The pin of `name` appended to the file `path` in one write.
static void append_pin(const std::string &path, const std::string &name, const std::string &fingerprint)
{
    make_directories(path);
    const std::string line = name + " " + fingerprint + "\n";
    const int fd = open(path.c_str(), O_WRONLY | O_APPEND | O_CREAT | O_CLOEXEC, kPinsMode);
    if (fd < 0)
        system_error("the pins' file " + path);
    const ssize_t written = write(fd, line.data(), line.size());
    const int error = errno;
    close(fd);
    errno = error;
    if (written < 0)
        system_error("the pins' file " + path);
    if (static_cast<size_t>(written) != line.size())
        throw std::runtime_error("the pins' file " + path + ": the pin written in part, mend its last line");
}

bool is_fingerprint(const std::string &digits)
{
    return digits.size() == ZESDR_FINGERPRINT_DIGITS &&
           std::all_of(digits.begin(), digits.end(), [](unsigned char c) { return std::isxdigit(c); });
}

void check_pin(const std::string &path, const std::string &name, const std::string &fingerprint,
               const std::string &given)
{
    // The board's pin, the same or another; a fingerprint given that is
    // not the certificate's refused even where the pin holds.
    const std::string pinned = read_pin(path, name);
    std::string lower = given;
    std::transform(lower.begin(), lower.end(), lower.begin(), [](unsigned char c) { return std::tolower(c); });
    if (pinned == fingerprint && (given.empty() || lower == fingerprint))
        return;
    if (pinned == fingerprint)
        throw std::runtime_error(name + "'s certificate is " + fingerprint + ", as pinned in " + path + ", not " +
                                 given + " as given: " + kPinHint);
    if (!pinned.empty())
        throw std::runtime_error(name + "'s certificate is " + fingerprint + ", not " + pinned + " as pinned in " + path +
                                 ": another machine answers, or the board's certificate changed; " + kPinHint);

    // No pin: taken only for the fingerprint the user checked.
    if (lower != fingerprint)
        throw std::runtime_error(name + " is not pinned in " + path + "; its certificate is " + fingerprint +
                                 (given.empty() ? "" : ", not " + given + " as given") + ": " + kPinHint +
                                 ", then give it with --fingerprint FINGERPRINT or [server] fingerprint");
    append_pin(path, name, fingerprint);
}

}  // namespace record
