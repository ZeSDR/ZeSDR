/*
 * recorder.h: the take: receiving, splitting and writing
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
 * Three stages, each in its own threads, joined by queues: receiving (the
 * calling thread) into Blocks, splitting them (Take or SpectrumTake, one
 * thread), writing the files (Writer, a thread each: one a stream, or one
 * for all with `multiplex`; SpectrumWriter for the spectra). A split
 * Block's buffers go back to the kernel before the Block is filled again.
 * The first packet that carries samples or a spectrum's bins tells the
 * source (the plain stream, the downmixers or the spectrum engine) and
 * opens the files. The live figures come from a thread of their own
 * (Status); at the end PREFIX.json describes the files (description.h),
 * and with `sigmf` each data file of samples gets its SigMF metadata
 * (sigmf.h).
 *
 * With [play] a Player (app/player.h) plays a file beside the take: its
 * sender on a thread of its own, on the same socket, the receive thread
 * handing it each datagram as it comes, so that it hears the board's
 * announcements; with [record] too in full duplex, else alone, nothing
 * recorded. Its file is checked before the socket is opened. The take ends
 * once the file is played, and the play's figures join the take's.
 *
 * A take that cannot start (a file that cannot be made, a common rate no
 * interpolation makes, samples without a rate, spectra with a setting of
 * samples) leaves no file. A write that fails ends the take at once: the
 * files are described as they are, the failure as the take's end.
 */

#ifndef __ZESDR_PLAY_APP_RECORDER_H__
#define __ZESDR_PLAY_APP_RECORDER_H__

#include <atomic>
#include <map>
#include <memory>
#include <mutex>
#include <optional>
#include <string>
#include <utility>
#include <vector>

#include "app/player.h"
#include "display/status.h"
#include "metadata/description.h"
#include "net/receiver.h"
#include "output/spectrum_writer.h"
#include "output/writer.h"
#include "util/queue.h"
#include "settings/settings.h"
#include "take/spectrum_take.h"
#include "take/take.h"
#include "util/common.h"

namespace record {

class Recorder {
  public:
    // The files that could be made checked to be new, the socket and the
    // receive area opened.
    explicit Recorder(const Settings &settings);

    // Records until `stop`, the take's end or its limits; 0 when a take
    // was recorded, 1 when no packet with samples or spectra came, 2 on an
    // error.
    int run(const std::atomic<bool> &stop);

    // The UDP port the socket is bound to, and the socket connected to the
    // board's `address` and the slot's `port` (Receiver::take_from), for
    // the radio server's client (app/server_take.h).
    uint16_t port() const { return receiver_->port(); }
    void take_from(const std::string &address, uint16_t port) { receiver_->take_from(address, port); }

    // The scan the server's client set up, which a take of spectra's
    // description holds (ARCH-123); before run().
    void describe_scan(const ScanDescription &scan) { scan_ = scan; }

    // The downmixers the server's client set up, which a take of their
    // samples' description and its SigMF files hold (ARCH-124); before
    // run().
    void describe_downmix(const DownmixDescription &downmix) { downmix_ = downmix; }

    // The terminal's lines, which the server's client writes its start on.
    Status &display() { return display_; }

    // The play, with [play]; null without it.
    Player *player() { return player_.get(); }

  private:
    bool receive(const std::atomic<bool> &stop);   // true: the take ran its whole length
    void split();
    bool start_take(const Block &block, size_t *first);
    void start_samples(std::unique_ptr<Layout> layout, const Header &header);
    void start_spectra(const SpectrumHeader &header);
    bool samples_only() const;
    void open_files(const Layout &layout);
    void show_status(const std::atomic<bool> &done);
    // A warning line when the bound socket's buffer, as the kernel set it,
    // is below kWarnSocketMiB, naming what holds it there.
    void warn_of_a_small_socket_buffer();
    Figures figures();
    int factor(const Layout &layout, int stream) const;
    std::string path(const std::string &name, const char *extension) const;
    TakeTotals totals(const std::string &ended, const Figures &total) const;
    void finish_take(const std::string &failure, const Figures &total);
    void finish_spectra(const std::string &failure, const Figures &total);
    void finish_play(const std::string &failure, const Figures &total);
    std::string ended(const std::string &failure, bool by_itself, const std::string &reason) const;
    void show_play();
    double centre(const Layout &layout, int n) const;
    void write_sigmf_files();

    Settings settings_;
    MadeDirectories directories_;   // the prefix's, removed at the end where empty: destroyed after the files
    std::unique_ptr<Player> player_;
    std::string description_;
    std::unique_ptr<Receiver> receiver_;
    std::vector<std::unique_ptr<Block> > blocks_;
    Queue<Block *> work_;           // filled, to be split
    Queue<Block *> done_;           // split, their buffers to go back to the kernel
    std::unique_ptr<Take> take_;                             // a take of samples, or
    std::unique_ptr<SpectrumTake> spectra_;                  // one of spectra
    std::unique_ptr<SpectrumWriter> spectrum_writer_;        // and its file's writer
    std::optional<ScanDescription> scan_;                    // the scan set up, for its description
    std::optional<DownmixDescription> downmix_;              // the downmixers set up, for theirs
    std::vector<std::unique_ptr<Writer> > writers_;
    std::vector<std::string> paths_;                         // each writer's file
    std::vector<std::string> metadata_;                      // and its SigMF metadata's
    std::map<int, std::pair<Writer *, size_t> > routes_;     // a stream's writer and its place in it
    std::mutex writers_mutex_;
    std::atomic<bool> take_ended_;                           // by the take, a failure or a failed write
    std::string failure_;
    uint64_t passed_over_;                                   // packets before the take's first
    Status display_;
    std::atomic<uint64_t> packets_, payload_, wire_, lost_, lost_units_;
    std::atomic<double> seconds_;   // from the first packet to the last
    timespec started_;              // the first packet's time
};

}  // namespace record

#endif /* __ZESDR_PLAY_APP_RECORDER_H__ */
