/*
 * file_output.h: a new file, written through a buffer of its own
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
 * The file is made new (an existing one is never opened) and written in
 * blocks of the buffer's size. A write that fails is the file's last: the
 * error is kept, what comes after it is dropped, and written() says how
 * many bytes the file holds.
 */

#ifndef __ZESDR_PLAY_OUTPUT_FILE_OUTPUT_H__
#define __ZESDR_PLAY_OUTPUT_FILE_OUTPUT_H__

#include <cstddef>
#include <cstdint>
#include <string>
#include <vector>

namespace record {

class FileOutput {
  public:
    // `path` made new, with a buffer of `buffer_bytes` (above 0); throws
    // when the file exists or cannot be made.
    FileOutput(const std::string &path, size_t buffer_bytes);
    ~FileOutput();

    void write(const void *data, size_t bytes);
    void close();                               // the rest written
    void remove();                              // closed and deleted: a take that did not start
    uint64_t written() const { return written_; }   // the bytes in the file
    const std::string &error() const { return error_; }   // empty: none

  private:
    void drain();

    std::string path_;
    int fd_;
    std::vector<uint8_t> buffer_;
    size_t used_;
    uint64_t written_;
    std::string error_;
};

}  // namespace record

#endif /* __ZESDR_PLAY_OUTPUT_FILE_OUTPUT_H__ */
