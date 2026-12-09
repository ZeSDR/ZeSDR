/*
 * file_output.cc: a new file, written through a buffer of its own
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

#include "output/file_output.h"

#include <fcntl.h>
#include <unistd.h>

#include <algorithm>
#include <cerrno>
#include <cstring>

#include "util/common.h"

namespace record {

FileOutput::FileOutput(const std::string &path, size_t buffer_bytes)
    : path_(path), buffer_(buffer_bytes), used_(0), written_(0)
{
    fd_ = open(path.c_str(), O_WRONLY | O_CREAT | O_EXCL, 0644);
    if (fd_ < 0)
        system_error(path);
}

FileOutput::~FileOutput() { close(); }

void FileOutput::write(const void *data, size_t bytes)
{
    const uint8_t *p = static_cast<const uint8_t *>(data);
    while (bytes && error_.empty()) {
        const size_t n = std::min(bytes, buffer_.size() - used_);
        memcpy(&buffer_[used_], p, n);
        used_ += n;
        p += n;
        bytes -= n;
        if (used_ == buffer_.size())
            drain();
    }
}

// The buffer to the file. After an error nothing more is written: the
// file ends where the write failed, without a hole behind it.
void FileOutput::drain()
{
    for (size_t at = 0; at < used_ && error_.empty();) {
        const ssize_t n = ::write(fd_, &buffer_[at], used_ - at);
        if (n < 0) {
            if (errno != EINTR)
                error_ = strerror(errno);
            continue;
        }
        at += static_cast<size_t>(n);
        written_ += static_cast<uint64_t>(n);
    }
    used_ = 0;
}

void FileOutput::close()
{
    if (fd_ < 0)
        return;
    drain();
    if (::close(fd_) < 0 && error_.empty())
        error_ = strerror(errno);
    fd_ = -1;
}

void FileOutput::remove()
{
    used_ = 0;
    close();
    unlink(path_.c_str());
}

}  // namespace record
