#
# radio.py: the radio by its settings' names: rx and tx, init, the
# spectrum engine
#
# Copyright (c) 2026 Milosch Meriac <meriac@bitqan.ae>
#    developed at Bitqan Systems Design (bitqan.ae)
#         From Idea to Manufacturable Product
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#
# SPDX-License-Identifier: Apache-2.0
#
#
# The radio's common steps by name (REQ-HOST-004), on the lease (control.py)
# and the requests by name (requests.py), with the names of the Python library
# on the board's earlier service: radio.rx and radio.tx with lo, rate,
# bandwidth and gain as properties, init(mode, rx=, tx=), and the spectrum
# engine's scans.
#
#     with Board.connect("zesdr-DA5F.local") as board, Radio(board) as radio:
#         radio.init("1r1t", rx=1, tx=1)
#         radio.rx.rate = 61.44e6
#         radio.rx.lo = 2.44e9
#         print(radio.rx.gain)                 [20.0, 20.0]
#
# A frequency is in Hz, a whole number (a float such as 61.44e6 is taken
# when it is one); a gain in dB, both channels' as a list when read. Every
# request goes with the lease's epoch: a Radio is the lease, taken when it
# is entered and given back when it is left, the radio then powered down
# (ARCH-108). The words are words.py's, which the command line shares.
# NumPy is needed for the spectrum engine's scans alone: spectrum.py is
# imported by spectrum(), so that a program that only sets the radio needs
# no more than the package's four packages.

from .bandplan import whole_hz
from .words import RADIO_ENABLE, RADIO_MDB, RADIO_MODES, RADIO_SETTINGS, RADIO_TONE_TARGETS

RADIO_HZ_FIELD = "{}_hz"                       # A frequency setting's field in RadioReply.


class Frequency:
    """A frequency setting of rx or tx (lo, rate, bandwidth), read and set
    as an attribute, in Hz."""

    def __set_name__(self, owner, name):
        """Takes the attribute's name, the setting's word."""
        self.setting, self.field, self.word = RADIO_SETTINGS[name], RADIO_HZ_FIELD.format(name), name

    def __get__(self, path, owner=None):
        """The setting as the chip reports it, in Hz."""
        if path is None:
            return self
        return getattr(path.read(self.setting), self.field)

    def __set__(self, path, hz):
        """Sets it to `hz`, a whole number of Hz; ValueError otherwise,
        ZesdrError for a value the chip refuses."""
        path.write(self.setting, hz=whole_hz(hz, f"{path.name} {self.word}"))


class Path:
    """Receive (radio.rx) or transmit (radio.tx): lo, rate and bandwidth
    in Hz, gain in dB."""

    lo = Frequency()
    rate = Frequency()
    bandwidth = Frequency()

    def __init__(self, radio, name):
        """Takes the radio and the path's name, rx or tx."""
        self.radio, self.name = radio, name

    def read(self, setting):
        """The RadioReply of the setting `setting` (its enumeration's
        name)."""
        return self.radio.request(f"{self.name}_get", setting=setting)

    def write(self, setting, **value):
        """Sets `setting` to `value`, hz= or gain_mdb=."""
        self.radio.request(f"{self.name}_set", setting=setting, **value)

    @property
    def gain(self):
        """Both channels' gain in dB: receive in whole dB, transmit 0 to
        -89.75 in steps of 0.25."""
        return [mdb / RADIO_MDB for mdb in self.read(RADIO_SETTINGS["gain"]).gain_mdb]

    @gain.setter
    def gain(self, db):
        """Sets both channels' gain to `db`; ZesdrError for one the chip
        refuses or off its step."""
        self.set_gain(db)

    def set_gain(self, db, channel=None):
        """Sets the gain to `db`: every channel's, or with `channel` (1 or
        2) that channel's alone, so that two paths of different gain, TX1
        behind the board's amplifier and TX2 without one, come out alike
        (REQ-RAD-002, REQ-DEV-009). ZesdrError for a gain the chip refuses,
        or a channel the mode lacks."""
        fields = {} if channel is None else {"channel": channel}
        self.write(RADIO_SETTINGS["gain"], gain_mdb=round(db * RADIO_MDB), **fields)


class Radio:
    """The radio of a board, by its settings' names. As a context manager
    it takes the lease (board.control(), waiting in the line, `queued`
    told each place) and gives it back at its end."""

    def __init__(self, board, *, wait=True, queued=None, lease=None):
        """Takes the Board; `wait` and `queued` as board.control() takes
        them; or `lease`, one already held (what board.control() gave
        when entered), which it uses and neither takes nor gives back:
        it is no context manager then."""
        self.board, self.lease = board, lease
        self.control = None if lease else board.control(wait=wait, queued=queued)
        self.rx, self.tx = Path(self, "rx"), Path(self, "tx")

    def __enter__(self):
        """Takes the lease; the radio, powered up."""
        self.lease = self.control.__enter__()
        return self

    def __exit__(self, *exc):
        """Gives the lease back: the radio powered down."""
        return self.control.__exit__(*exc)

    def request(self, name, /, progress=None, **fields):
        """board.request() with the lease's epoch: any request by its name
        and fields, its reply returned."""
        return self.lease.request(name, progress=progress, **fields)

    def init(self, mode="2r2t", rx=1, tx=1, tune=True):
        """The chip set up anew: "2r2t", both channels each way, or "1r1t",
        receive channel `rx` and transmit channel `tx` (1 or 2 each); then,
        with `tune`, the data port's delays tuned, as every set-up needs.
        Returns init's StatusReply. ValueError for another mode."""
        if mode not in RADIO_MODES:
            raise ValueError(f"the mode {mode!r} is none of {', '.join(RADIO_MODES)}")
        channels = dict(rx_channel=rx, tx_channel=tx) if mode == "1r1t" else {}
        reply = self.request("init", mode=RADIO_MODES[mode], **channels)
        if tune:
            self.tune()
        return reply

    def tune(self, words=0):
        """The data port's delays tuned, with `words` words a point (0:
        the server's default); its TuneReply."""
        return self.request("tune", words=words)

    def reset(self):
        """The chip reset: its settings gone until init."""
        return self.request("reset")

    def enable(self, word=None):
        """Which directions are on (1 receive, 2 transmit, 4 the chip held
        in reset), after switching them by `word` when given: "rx", "tx",
        "both", "off" or "reset". ValueError, nothing sent, for another
        word."""
        if word is None:
            return self.request("enable_get").enable
        if word not in RADIO_ENABLE:
            raise ValueError(f"the word {word!r} is none of {', '.join(RADIO_ENABLE)}")
        return self.request("enable_set", word=RADIO_ENABLE[word]).enable

    def status(self):
        """The chip's state, a StatusReply, with the FPGA's temperature
        and supplies in its `fpga` where the board reads them
        (ARCH-133)."""
        return self.request("status")

    def info(self):
        """The chip's identity and the features the board's gateware has,
        an InfoReply: `features`, their names (ARCH-131, REQ-RAD-013)."""
        return self.request("info")

    def loopback(self, on):
        """The chip's digital loopback on or off: what the transmit port
        is sent comes back on the receive port. Its LoopbackReply."""
        return self.request("loopback", on=bool(on))

    def tone(self, fraction=None, level_db=0, channels=0, target="tx"):
        """The chip's test tone into its transmit path, or its receive
        path with `target` "rx", at `fraction` (1 to 4) 32nds of the sample
        rate, `level_db` (0, 6, 12 or 18) dB below full scale, on
        `channels` (1 to 3; 0 both); with no `fraction`, the tone off. Its
        ToneReply. ValueError, nothing sent, for another target; the
        server refuses the rest."""
        if fraction is None:
            return self.request("tone_off")
        if target not in RADIO_TONE_TARGETS:
            raise ValueError(f"the target {target!r} is none of {', '.join(RADIO_TONE_TARGETS)}")
        return self.request("tone", target=RADIO_TONE_TARGETS[target], fraction=fraction, level_db=level_db,
                            channels=channels)

    def spectrum(self, plan, timeout=None, checks=True):
        """The spectrum engine scanning `plan` (a BandPlan), as a context
        manager whose iteration gives the scans (spectrum.Spectrum);
        `timeout` the seconds without a scan before it raises TimeoutError
        (None: spectrum.SPECTRUM_TIMEOUT). Needs init in 1R1T and the
        receive rate of the plan. `checks`: the network checks run and
        report on standard error. Imports spectrum.py, and with it NumPy,
        here alone."""
        from .spectrum import Spectrum
        return Spectrum(self, plan, timeout, checks)
