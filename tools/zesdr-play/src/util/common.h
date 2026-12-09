/*
 * common.h: what more than one module of the recorder uses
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
 * The bytes a datagram takes on the wire, the errors of the system's calls,
 * the file system's few needs, the home directory, the shipped directory,
 * and the local time as text.
 */

#ifndef __ZESDR_PLAY_UTIL_COMMON_H__
#define __ZESDR_PLAY_UTIL_COMMON_H__

#include <cstddef>
#include <cstdint>
#include <ctime>
#include <string>
#include <vector>

namespace record {

const size_t kKiB = size_t(1) << 10;
const size_t kMiB = size_t(1) << 20;

// `bytes` for a person: whole MiB, or whole KiB below a MiB ("256 MiB",
// "208 KiB").
std::string size_text(size_t bytes);

// ---- Ethernet ----

// What surrounds a UDP datagram on the wire, in bytes: its UDP and IPv4
// headers, the Ethernet header and frame check sequence, the preamble with
// its start delimiter, and the gap before the next frame. A frame shorter
// than kMinFrame is padded to it. No VLAN tag; no IP fragments (a slot's
// datagram fits its MTU).
const size_t kUdpHeader = 8;
const size_t kIpv4Header = 20;
const size_t kEthernetHeader = 14;
const size_t kFrameCheck = 4;
const size_t kPreamble = 8;
const size_t kInterframeGap = 12;
const size_t kMinFrame = 64;

// The bytes a datagram of `payload` bytes of UDP payload takes on the wire,
// preamble and gap included: what a link's Mbit/s are made of.
uint64_t wire_bytes(size_t payload);

// ---- Errors ----

// Throws std::runtime_error: `what` and the text of errno.
[[noreturn]] void system_error(const std::string &what);

// ---- Files ----

bool file_exists(const std::string &path);

// The directories a take's prefix needs, made where missing and removed
// again at the end where they are still empty, the deepest first: a take
// that never began leaves none behind.
class MadeDirectories {
  public:
    MadeDirectories() = default;
    MadeDirectories(const MadeDirectories &) = delete;
    MadeDirectories &operator=(const MadeDirectories &) = delete;
    ~MadeDirectories();

    // The directories above `path` made where missing (mkdir -p of its
    // parent), each one made kept to be removed.
    void make_parents(const std::string &path);

  private:
    std::vector<std::string> made_;  // in the order they were made
};

// The user's home directory: HOME, else the password database's.
std::string home_directory();

// `path` with a ~ at its start, alone or before a /, the home directory.
std::string expand_home(const std::string &path);

// The shipped directory, of the bands file and the shipped takes: the
// parent of this binary's directory, then share/zesdr (ARCH-120).
std::string shipped_directory();

// ---- Time ----

// An instant, local: 2026-11-29T16:50:01.123+04:00.
std::string iso_time_local(const timespec &when);

// An instant, UTC as SigMF has it: 2026-11-29T12:50:01.123Z.
std::string iso_time_utc(const timespec &when);

// Now, local, for a file name: 20261129-165001.
std::string file_stamp_now();

// Seconds as minutes and seconds: 3:07.
std::string minutes_seconds(double seconds);

}  // namespace record

#endif /* __ZESDR_PLAY_UTIL_COMMON_H__ */
