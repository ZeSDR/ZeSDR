/*
 * recorder.cc: the take: receiving, splitting and writing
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

#include "app/recorder.h"

#include <algorithm>
#include <chrono>
#include <cstdio>
#include <fstream>
#include <stdexcept>
#include <thread>

#include "util/common.h"
#include "util/config.h"
#include "metadata/description.h"
#include "metadata/sigmf.h"

namespace record {

typedef std::chrono::steady_clock Clock;

static double since(Clock::time_point from, Clock::time_point to)
{
    return std::chrono::duration<double>(to - from).count();
}

Recorder::Recorder(const Settings &settings)
    : settings_(settings), take_ended_(false), passed_over_(0),
      display_(settings.take.silent, settings.take.plain, settings.take.seconds, settings.take.mbit), packets_(0),
      payload_(0), wire_(0), lost_(0), lost_units_(0), seconds_(0), started_()
{
    // The file to play, checked against the settings before anything else.
    if (settings.play.given)
        player_.reset(new Player(settings));

    // Every file the take could make is new: checked before anything is
    // received, and again when each is made.
    description_ = settings.take.out + ".json";
    std::vector<std::string> names = Layout::names();
    names.push_back("");
    std::vector<std::string> taken(1, description_);
    for (const std::string &name : names) {
        taken.push_back(path(name, ".sc16"));
        if (settings.record.sigmf)
            taken.push_back(path(name, ".sigmf-meta"));
    }
    taken.push_back(path("", ".spectra"));
    for (const std::string &p : taken)
        if (file_exists(p))
            throw std::runtime_error(p + " exists");
    directories_.make_parents(settings.take.out);
    receiver_.reset(
        new Receiver(settings.take.bind, settings.take.port, settings.record.buffer_mib * kMiB,
                     settings.record.ring_mib * kMiB));
    // As many Blocks as the receive area can fill at once, and one more.
    for (size_t i = 0; i <= receiver_->blocks(); ++i) {
        blocks_.emplace_back(new Block);
        done_.push(blocks_.back().get());
    }
}

// PREFIX-NAME.sc16, or PREFIX.sc16 for the one file of all (no name).
std::string Recorder::path(const std::string &name, const char *extension) const
{
    return settings_.take.out + (name.empty() ? "" : "-" + name) + extension;
}

// How many times `stream` of `layout` is interpolated: to the fastest
// stream's rate with common_rate, else not (1).
int Recorder::factor(const Layout &layout, int stream) const
{
    if (!settings_.record.common_rate)
        return 1;
    return layout.decimation(stream) / layout.smallest_decimation();
}

// The kernel's net.core.rmem_max in bytes, or 0 where it cannot be read.
static size_t rmem_max()
{
    std::ifstream file(kRmemMaxPath);
    size_t bytes = 0;
    return file >> bytes ? bytes : 0;
}

void Recorder::warn_of_a_small_socket_buffer()
{
    // What the kernel set on the bound socket, against the threshold.
    const size_t set = receiver_->socket_bytes();
    if (set >= kWarnSocketMiB * kMiB)
        return;

    // Each cause that holds: [record] buffer asked for too little, and
    // net.core.rmem_max under what the fix asks for, the larger of buffer
    // and the threshold (where the limit cannot be read: the kernel set
    // less than was asked). Both are named in one warning, so that one fix
    // suffices.
    const size_t wanted = std::max(settings_.record.buffer_mib, kWarnSocketMiB) * kMiB;
    const size_t limit = rmem_max();
    std::string causes;
    if (settings_.record.buffer_mib < kWarnSocketMiB)
        causes += "; raise [record] buffer to " + std::to_string(kWarnSocketMiB) + " or more";
    if (limit ? limit < wanted : set < settings_.record.buffer_mib * kMiB)
        causes += "; net.core.rmem_max caps it, raise it: sudo sysctl -w net.core.rmem_max=" +
                  std::to_string(wanted);
    display_.line("Warning", "socket buffer " + size_text(set) + ", under " + std::to_string(kWarnSocketMiB) +
                                 " MiB: packets may be lost" + causes,
                  true);
}

int Recorder::run(const std::atomic<bool> &stop)
{
    display_.line("Listening", settings_.take.bind + " port " + std::to_string(receiver_->port()));
    display_.line("Buffers", "socket " + size_text(receiver_->socket_bytes()) + ", io_uring " +
                                 size_text(receiver_->ring_bytes()));
    warn_of_a_small_socket_buffer();
    const RecordSettings &r = settings_.record;
    if (settings_.records())
        display_.line("Into", (r.multiplex ? path("", ".sc16") + ", multiplexed" : settings_.take.out + "-*.sc16") +
                                  (r.common_rate && !r.multiplex ? ", at a common rate" : "") +
                                  (samples_only() ? "" : " or " + path("", ".spectra")));
    if (player_)
        show_play();
    std::thread splitter(&Recorder::split, this);
    std::atomic<bool> done(false);
    std::thread status(&Recorder::show_status, this, std::cref(done));

    // The play's sender, hearing the board through the receive thread.
    if (player_) {
        Player *player = player_.get();
        receiver_->watch([player](const uint8_t *datagram, uint32_t length) { player->heard(datagram, length); });
        player_->start(receiver_->descriptor());
    }
    // A receive that fails (the socket, io_uring) ends the take like a
    // write that fails: both threads joined, its files described. Its
    // message is kept apart until then, as the splitter writes failure_.
    bool complete = false;
    std::string received;
    try {
        complete = receive(stop);
    } catch (const std::exception &e) {
        received = e.what();
    }
    work_.push(nullptr);
    splitter.join();
    done = true;
    status.join();
    // The play's end: its sender stopped, the stream's counts read.
    const std::string playing = player_ ? player_->finish() : std::string();
    // The receive's own losses, read once it has ended, for the summary
    // and the description.
    Figures total = figures();
    total.ring_refills = receiver_->ring_refills();
    try {
        total.socket_dropped = receiver_->socket_dropped();
    } catch (const std::exception &e) {
        if (received.empty())
            received = e.what();
    }
    if (failure_.empty())
        failure_ = received.empty() ? playing : received;
    display_.end(total, complete);
    if (player_)
        display_.played(player_->totals());
    // What failed: the take's start, its splitting, or a file's write. The
    // files of a take that began are described as they are, also then.
    for (size_t w = 0; w < writers_.size(); ++w)
        if (!writers_[w]->error().empty() && failure_.empty())
            failure_ = paths_[w] + ": " + writers_[w]->error();
    if (spectrum_writer_ && !spectrum_writer_->error().empty() && failure_.empty())
        failure_ = path("", ".spectra") + ": " + spectrum_writer_->error();
    if (!failure_.empty())
        display_.error(failure_);
    if (take_)
        finish_take(failure_, total);
    if (spectra_)
        finish_spectra(failure_, total);
    if (player_ && !take_ && player_->packets())
        finish_play(failure_, total);
    if (!failure_.empty())
        return 2;
    if (player_ && !player_->packets()) {
        display_.error("nothing was played: no announcement of the board's space came");
        return 1;
    }
    if (!take_ && !spectra_ && !player_) {
        if (packets_)
            display_.error(std::to_string(packets_.load()) + " packets came, none with samples or spectra");
        else
            display_.error("no packet came");
        return 1;
    }
    return 0;
}

// The receiving loop: Blocks filled and handed on, the figures counted,
// the take's limits watched.
bool Recorder::receive(const std::atomic<bool> &stop)
{
    const Clock::time_point opened = Clock::now();
    Clock::time_point first = opened, last = opened;
    std::vector<Block *> spare;
    bool started = false;
    while (!stop && !take_ended_) {
        // The split Blocks' buffers back to the kernel first; then one to
        // fill.
        Block *block = nullptr;
        while (done_.try_pop(&block)) {
            receiver_->recycle(block);
            spare.push_back(block);
        }
        if (spare.empty()) {
            block = done_.pop();
            receiver_->recycle(block);
        } else {
            block = spare.back();
            spare.pop_back();
        }
        const Clock::time_point before = Clock::now();
        const size_t got = receiver_->fill(block, kTickMs);
        const Clock::time_point now = Clock::now();
        if (got) {
            if (!started) {         // the take's clock from before its first datagrams came
                started = true;
                first = before;
                clock_gettime(CLOCK_REALTIME, &started_);
            }
            last = now;
            uint64_t payload = 0, wire = 0;
            for (size_t i = 0; i < block->count; ++i) {
                payload += block->lengths[i];
                wire += wire_bytes(block->lengths[i]);
            }
            packets_ += got;
            payload_ += payload;
            wire_ += wire;
            seconds_ = since(first, last);
            work_.push(block);
        } else {
            spare.push_back(block);
        }
        if (settings_.take.seconds > 0 && started && since(first, now) >= settings_.take.seconds)
            return true;
        if (settings_.take.idle > 0 && since(started ? last : opened, now) >= settings_.take.idle)
            return false;

        // The play: its file played to the end, or a send that failed.
        if (player_ && player_->done())
            return true;
        if (player_ && player_->failed())
            return false;
    }
    return false;
}

// The splitting thread: each Block's samples, or its spectra's records, to
// the writers. Once the take has ended (by itself, a failure or a write
// that failed) a Block only goes back; before the take's first packet its
// datagrams are passed over.
void Recorder::split()
{
    for (;;) {
        Block *block = work_.pop();
        if (!block)
            break;
        try {
            // The take's end read once: a writer may set it meanwhile.
            const bool ended = take_ended_;
            size_t first = 0;
            if (!ended && (take_ || spectra_ || start_take(*block, &first))) {
                passed_over_ += first;
                if (take_) {
                    take_->split(*block, first, [this](int n, Chunk chunk) {
                        routes_[n].first->push(routes_[n].second, std::move(chunk));
                    });
                    lost_ = take_->lost_packets();
                    lost_units_ = take_->lost_units();
                } else {
                    spectra_->split(*block, first,
                                    [this](std::vector<uint8_t> record) { spectrum_writer_->push(std::move(record)); });
                    lost_ = spectra_->lost();
                    lost_units_ = spectra_->incomplete();
                }
                if ((take_ && take_->ended()) || (spectra_ && spectra_->ended()))
                    take_ended_ = true;
            } else if (!ended) {
                passed_over_ += block->count;
            }
        } catch (const std::exception &e) {
            failure_ = e.what();
            take_ended_ = true;
        }
        done_.push(block);
    }
    // The take's end: a spectrum in assembly counted, every file finished.
    if (spectra_) {
        spectra_->finish();
        lost_units_ = spectra_->incomplete();
    }
    for (auto &w : writers_)
        w->finish();
    if (spectrum_writer_)
        spectrum_writer_->finish();
}

// The first datagram that carries samples or a spectrum's bins fixes the
// take and opens its files. A datagram whose length is not its header and
// its units, or whose header no take can have, does not begin one: what
// comes from the network is checked before it is read. False when the
// Block has none; else `first` is the datagram's number in the Block.
// Throws when the take cannot start (its files, its settings): no take
// then, and no file left.
bool Recorder::start_take(const Block &block, size_t *first)
{
    for (size_t i = 0; i < block.count; ++i) {
        // Samples: a header of theirs, a layout, its units all there.
        Header h;
        if (Header::parse(block.slot(i), block.lengths[i], &h)) {
            std::unique_ptr<Layout> layout = Layout::make(h);
            if (!layout || !Take::holds(*layout, h, block.lengths[i]))
                continue;
            start_samples(std::move(layout), h);
            *first = i;
            return true;
        }
        // A spectrum's block, checked whole as it is read.
        SpectrumHeader s;
        if (SpectrumHeader::parse(block.slot(i), block.lengths[i], &s)) {
            start_spectra(s);
            *first = i;
            return true;
        }
    }
    return false;
}

// A take of samples, of `layout`, from the packet with `header`: the
// packets do not carry the rate, so [record] rate is needed.
void Recorder::start_samples(std::unique_ptr<Layout> layout, const Header &header)
{
    if (!settings_.record.rate)
        throw std::runtime_error("[record] rate is needed for samples: the packets do not carry the receive sample "
                                 "rate");
    std::unique_ptr<Take> take(new Take(std::move(layout), header, settings_.record.rate));
    open_files(take->layout());
    take_ = std::move(take);
}

// Whether a setting of a take of samples alone was given.
bool Recorder::samples_only() const
{
    const RecordSettings &r = settings_.record;
    return r.common_rate || r.multiplex || r.sigmf || !r.frequency.empty();
}

// A take of spectra from the datagram with `header`, its file made new;
// a setting of samples refused, by its key (multiplex sets common_rate,
// so it is named first).
void Recorder::start_spectra(const SpectrumHeader &header)
{
    const RecordSettings &r = settings_.record;
    const char *key = r.multiplex             ? "multiplex"
                      : r.common_rate         ? "common_rate"
                      : r.sigmf               ? "sigmf"
                      : !r.frequency.empty()  ? "frequency"
                                              : nullptr;
    if (key)
        throw std::runtime_error("[record] " + std::string(key) + " is for samples, and the packets are spectra");
    std::unique_ptr<SpectrumTake> take(new SpectrumTake(header));
    std::unique_ptr<SpectrumWriter> writer(
        new SpectrumWriter(path("", ".spectra"), settings_.record.file_buffer_mib * kMiB, take->record_bytes(),
                           &take_ended_));
    std::lock_guard<std::mutex> lock(writers_mutex_);
    spectrum_writer_ = std::move(writer);
    spectra_ = std::move(take);
}

// The take's files: one for each stream of `layout`, or one for all
// (--multiplex), each with its writer and every stream's route to its
// place in one. All of them or, when one cannot be made, none: the ones
// made before it are deleted.
void Recorder::open_files(const Layout &layout)
{
    const std::vector<int> &streams = layout.streams();
    // Each file's name ("" for the one file of all) and its streams.
    std::vector<std::pair<std::string, std::vector<int> > > files;
    if (settings_.record.multiplex)
        files.push_back(std::make_pair(std::string(), streams));
    else
        for (int n : streams)
            files.push_back(std::make_pair(layout.name(n), std::vector<int>(1, n)));

    std::vector<std::unique_ptr<Writer> > writers;
    std::map<int, std::pair<Writer *, size_t> > routes;
    try {
        for (const auto &file : files) {
            std::vector<int> factors;
            for (int n : file.second)
                factors.push_back(factor(layout, n));
            writers.emplace_back(new Writer(path(file.first, ".sc16"), settings_.record.file_buffer_mib * kMiB, factors,
                                            &take_ended_));
            for (size_t p = 0; p < file.second.size(); ++p)
                routes[file.second[p]] = std::make_pair(writers.back().get(), p);
        }
    } catch (...) {
        for (auto &w : writers)
            w->remove();
        throw;
    }
    std::lock_guard<std::mutex> lock(writers_mutex_);
    for (const auto &file : files) {
        paths_.push_back(path(file.first, ".sc16"));
        metadata_.push_back(path(file.first, ".sigmf-meta"));
    }
    writers_ = std::move(writers);
    routes_ = std::move(routes);
}

Figures Recorder::figures()
{
    Figures f;
    f.seconds = seconds_;
    f.packets = packets_;
    f.payload = payload_;
    f.wire = wire_;
    f.lost = lost_;
    f.lost_frames = lost_units_;
    f.queued = work_.size();
    if (player_) {
        f.playing = true;
        f.tx_seconds = player_->seconds();
        f.tx_packets = player_->packets();
        f.tx_wire = player_->wire();
        f.tx_waits = player_->waits();
    }
    std::lock_guard<std::mutex> lock(writers_mutex_);
    for (const auto &w : writers_)
        f.written += w->bytes();
    if (spectrum_writer_) {
        f.spectra = true;
        f.written += spectrum_writer_->bytes();
    }
    return f;
}

void Recorder::show_status(const std::atomic<bool> &done)
{
    while (!done) {
        std::this_thread::sleep_for(std::chrono::milliseconds(kStatusMs));
        if (!done)
            display_.show(figures());
    }
}

// A file the take made, named on standard output.
static void made(const std::string &path)
{
    printf("%s\n", path.c_str());
    fflush(stdout);
}

// The figures the description takes from the receive: `ended` why the
// take ended, `total` the take's figures, the receive's losses among them.
TakeTotals Recorder::totals(const std::string &ended, const Figures &total) const
{
    TakeTotals totals;
    totals.started = iso_time_local(started_);
    totals.ended = ended;
    totals.passed_over = passed_over_;
    totals.rate = settings_.record.rate;
    totals.payload = total.payload;
    totals.wire = total.wire;
    totals.socket_dropped = total.socket_dropped;
    totals.ring_refills = total.ring_refills;
    return totals;
}

// PREFIX.json, the SigMF files, and the summary's last lines: the source,
// the files, the description, why the take ended: `failure` when it is
// not empty, else the take's own reason, else that it was stopped.
// `total` the take's figures, the receive's losses among them.
void Recorder::finish_take(const std::string &failure, const Figures &total)
{
    const Layout &l = take_->layout();
    std::vector<StreamFile> files;
    for (int n : l.streams()) {
        Writer *w = routes_[n].first;
        size_t index = 0;
        while (writers_[index].get() != w)
            ++index;
        StreamFile f;
        f.stream = n;
        f.path = paths_[index];
        f.position = routes_[n].second;
        f.channels = w->channels();
        f.factor = factor(l, n);
        f.samples = w->samples();
        files.push_back(f);
    }
    const TakeTotals totals = this->totals(ended(failure, take_->ended(), take_->reason()), total);
    // The files are the tool's result: each name on standard output, one
    // a line, once the file is written; the summary names them too.
    for (const std::string &p : paths_)
        made(p);
    const PlayTotals play = player_ ? player_->totals() : PlayTotals();
    write_description(description_, *take_, totals, files, player_ ? &play : nullptr, downmix_ ? &*downmix_ : nullptr);
    made(description_);
    display_.line("Source", l.type() == PACKET_TYPE_DMX_FRAMES ? "the downmixers" : "the IQ stream");
    for (size_t i = 0; i < paths_.size(); ++i)
        display_.line(i ? "" : "Files", paths_[i]);
    display_.line("Description", description_);
    if (settings_.record.sigmf) {
        write_sigmf_files();
        for (size_t i = 0; i < metadata_.size(); ++i) {
            made(metadata_[i]);
            display_.line(i ? "" : "SigMF", metadata_[i]);
        }
    }
    display_.line("Ended", totals.ended, totals.ended != "stopped" && totals.ended != "played");
}

// PREFIX.spectra and PREFIX.json of a take of spectra, and the summary's
// last lines, as finish_take() for samples.
void Recorder::finish_spectra(const std::string &failure, const Figures &total)
{
    const TakeTotals totals = this->totals(ended(failure, spectra_->ended(), spectra_->reason()), total);
    const std::string file = path("", ".spectra");
    made(file);
    write_spectrum_description(description_, *spectra_, totals, spectrum_writer_->records(),
                               scan_ ? &*scan_ : nullptr);
    made(description_);
    display_.line("Source", "the spectrum engine");
    display_.line("File", file);
    display_.line("Description", description_);
    display_.line("Ended", totals.ended, totals.ended != "stopped");
}

// Why the take ended: `failure` when it is not empty, else its own
// `reason` when it ended `by_itself`, else the play's end, else a stop.
std::string Recorder::ended(const std::string &failure, bool by_itself, const std::string &reason) const
{
    if (!failure.empty())
        return failure;
    if (by_itself)
        return reason;
    return player_ && player_->done() ? "played" : "stopped";
}

// PREFIX.json of a take that only played, and the summary's last lines.
void Recorder::finish_play(const std::string &failure, const Figures &total)
{
    const TakeTotals totals = this->totals(ended(failure, false, ""), total);
    write_play_description(description_, totals, player_->totals());
    made(description_);
    display_.line("Description", description_);
    display_.line("Ended", totals.ended, totals.ended != "stopped" && totals.ended != "played");
}

// The start's line of the play: the file, what it holds, how often it
// plays, on which channels.
void Recorder::show_play()
{
    const PlayFile &f = player_->file();
    const PlaySettings &p = settings_.play;
    char text[160];
    snprintf(text, sizeof text, ": %s, %u channel%s at %.0f Hz, %llu sets, ", f.kind(), f.channels(),
             f.channels() > 1 ? "s" : "", f.rate(), static_cast<unsigned long long>(f.sets()));
    const std::string times = !p.repeat ? "until the take ends" : p.repeat == 1 ? "once" : std::to_string(p.repeat) + " times";
    std::string on;
    for (unsigned c = 0; c < IQ_CHANNELS_MAX; ++c)
        if (p.channels >> c & 1)
            on += (on.empty() ? " on TX" : " and TX") + std::to_string(c + 1);
    display_.line("Play", f.path() + text + times + on + (settings_.records() ? ", in full duplex" : ""));
}

// Stream `n`'s centre in Hz, 0 where it is not known: for a downmixer
// zesdr-play set up, the receive LO and its offset, as the take's
// description has it (ARCH-124); else as [record] frequency gives it by
// the stream's name (rx1, rx2, a downmixer's number), which names no
// downmixer the tool sets up.
double Recorder::centre(const Layout &layout, int n) const
{
    const DownmixerDescription *set =
        downmix_ && layout.type() == PACKET_TYPE_DMX_FRAMES ? downmix_->of(n) : nullptr;
    if (set)
        return static_cast<double>(downmix_->centre(*set));
    const auto given = settings_.record.frequency.find(layout.name(n));
    return given != settings_.record.frequency.end() ? given->second : 0;
}

// Beside each data file its SigMF metadata: the file's rate and channels,
// the first packet's time and counter, each stream's centre (centre()),
// the lost packets' zeros.
void Recorder::write_sigmf_files()
{
    const Layout &l = take_->layout();
    for (size_t w = 0; w < writers_.size(); ++w) {
        std::vector<int> streams;                       // the file's, in its order
        for (int n : l.streams())
            if (routes_[n].first == writers_[w].get())
                streams.push_back(n);
        const int first = streams[0];
        SigmfFile file;
        file.dataset = paths_[w].substr(paths_[w].rfind('/') + 1);
        file.sample_rate = settings_.record.rate * factor(l, first) / l.decimation(first);
        file.channels = streams.size();
        file.datetime = iso_time_utc(started_);
        // The counter at sample 0 in the file's samples: a unit starts at a
        // multiple of its instants (a frame's DMX_FRAME_INSTANTS), which
        // every decimation divides.
        file.global_index = take_->first_counter() / l.decimation(first) * factor(l, first);
        file.hardware = "ZeSDR on an AntSDR E200 (AD9361)";
        file.frequency = -1;
        std::string what;
        for (size_t c = 0; c < streams.size(); ++c) {
            const int n = streams[c];
            const double hz = centre(l, n);
            file.frequency = file.frequency < 0 || file.frequency == hz ? hz : 0;   // one for all, or none
            char text[160];
            const std::string decimated = l.decimation(n) > 1 ? ", decimated by " + std::to_string(l.decimation(n)) : "";
            const std::string interpolated =
                factor(l, n) > 1 ? ", interpolated " + std::to_string(factor(l, n)) + " times" : "";
            snprintf(text, sizeof text, "%s%s%s%s%s", c ? "; " : "",
                     streams.size() > 1 ? ("channel " + std::to_string(c) + ": ").c_str() : "", l.what(n).c_str(),
                     decimated.c_str(), interpolated.c_str());
            what += text;
            if (hz > 0 && streams.size() > 1) {
                snprintf(text, sizeof text, " at %.1f Hz", hz);
                what += text;
            }
        }
        file.hardware += l.type() == PACKET_TYPE_DMX_FRAMES ? ", its downmixers" : ", its IQ stream";
        file.description = what;
        file.frequency = file.frequency > 0 ? file.frequency : 0;
        const uint64_t per_unit = l.samples_per_unit(first) * factor(l, first);
        for (const Take::Lost &run : take_->lost()) {
            const Gap gap = {run.first_unit * per_unit, run.units * per_unit};
            file.gaps.push_back(gap);
        }
        write_sigmf(metadata_[w], file);
    }
}

}  // namespace record
