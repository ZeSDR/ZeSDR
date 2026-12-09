#!/usr/bin/env python3
#
# loopdelay.py: how long a sample takes from TX1 to RX1, measured 10 000
# times at each of three carriers, as a distance in micrometres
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
# The idea, in four steps:
#   1. Send a short pulse from TX1. A cable (with an attenuator) carries
#      it back into RX1.
#   2. The radio runs in "full duplex": for every packet it plays, it
#      sends back what RX1 received at exactly the same sample instants.
#      So the reply shows the pulse shifted by the loop's delay.
#   3. Find that shift by cross-correlating the reply with the pulse we
#      sent, to a small fraction of one sample.
#   4. Take 10 000 replies. Every single reply is noisy, but averaging
#      replies makes the noise shrink: averaging N of them makes it about
#      sqrt(N) times smaller. Averaging is cheap (one addition a reply),
#      measuring is not (two FFTs): so the replies are averaged in groups
#      of 100, and only each group's average is measured. That gives 100
#      measurements, each about 10 times more precise than one reply, and
#      their mean about 100 times more precise.
#
# Times are tiny here: one sample at 61.44 MSPS lasts 16.3 ns, and light
# travels 4.9 m in that time. So we express each delay's deviation as the
# distance light travels in it, in micrometres (1 um = 3.3 fs of light).
#
# The phase does the same at the carrier: the received carrier's phase
# moves by 360 degrees for every wavelength (20 cm at 1.5 GHz, 5 cm at
# 6 GHz) the path grows, so the phase is a very fine ruler too.
#
# Run it where the radio server is (on the board: python3 loopdelay.py), or
# from a computer with ZeSDR's Python client: python3 loopdelay.py --board
# zesdr-XXXX.local. It needs TX1 cabled to RX1 through an attenuator.

import argparse
import time

import numpy as np

from zesdr_client import Board
from zesdr_client.iq import IQ
from zesdr_client.radio import Radio

# The physics.
SPEED_OF_LIGHT = 299_792_458.0          # metres a second, in vacuum

# The measurement's settings.
FREQUENCIES = [1.5e9, 3.0e9, 6.0e9]     # the carriers, in Hz
RATE = 61.44e6                          # samples a second, each way
RECORDINGS = 10_000                     # replies recorded at each carrier
GROUP = 100                             # replies averaged before one measurement
TX_GAIN = -40                           # dB: TX1's attenuation (keep RX1 well below its limit)
RX_GAIN = 10                            # dB: RX1's gain
PULSE_LENGTH = 128                      # samples of the pulse at the packet's start
UPSAMPLE = 8                            # the correlation looked at 8 times finer than a sample


def make_pulse(packet_length):
    """A packet: a short chirp (a tone sweeping across the band) with soft
    edges, then zeros, so that its echo is easy to find. Returns complex
    samples at half of full scale."""
    t = np.arange(PULSE_LENGTH)
    sweep = np.exp(1j * np.pi * 0.5 * (t - PULSE_LENGTH / 2) ** 2 / PULSE_LENGTH)   # -0.25 to +0.25 of the rate
    packet = np.zeros(packet_length, np.complex64)
    packet[:PULSE_LENGTH] = 0.5 * np.hamming(PULSE_LENGTH) * sweep
    return packet


def measure(reply, pulse_spectrum, n):
    """The delay (in samples) and the phase (in degrees) of the pulse in one
    reply: the cross-correlation computed through the FFT, looked at
    UPSAMPLE times finer than a sample, its highest point refined by a
    parabola through it and its two neighbours."""
    # Cross-correlation: multiply the reply's spectrum by the pulse's
    # conjugated spectrum, then pad with zeros to look at it more finely.
    product = np.fft.fft(reply, n) * pulse_spectrum
    padded = np.zeros(n * UPSAMPLE, np.complex128)
    half = n // 2
    padded[:half], padded[-half:] = product[:half], product[-half:]
    correlation = np.fft.ifft(padded)

    # The highest point, and a parabola through it and its neighbours.
    magnitude = np.abs(correlation)
    k = int(np.argmax(magnitude))
    left, centre, right = magnitude[k - 1], magnitude[k], magnitude[(k + 1) % len(magnitude)]
    shift = 0.5 * (left - right) / (left - 2 * centre + right)
    delay = (k + shift) / UPSAMPLE
    phase = np.degrees(np.angle(correlation[k]))
    return delay, phase


def record(radio, frequency):
    """RECORDINGS replies at `frequency`, averaged in groups of GROUP, each
    group's average measured: the LOs tuned, the stream in full duplex, the
    next packet always sent before the last reply is added. Returns the
    groups' delays (samples), their phases (degrees) and the seconds it
    took."""
    # Both directions on the carrier.
    radio.rx.lo = radio.tx.lo = frequency

    with IQ(radio, checks=False) as iq:
        # Full duplex: a reply for every packet played, on RX1.
        iq.stream_duplex(True)
        iq.stream_rx(1)
        iq.stream_tx(True)

        # The packet, and the pulse's spectrum for the correlation.
        sets = iq.max_sets(1)
        packet = make_pulse(sets)
        n = 2 * sets
        pulse_spectrum = np.conj(np.fft.fft(packet, n))

        # Pipelined: one packet always on its way while the last one's reply
        # is added to its group's sum; each full group's average measured.
        groups = RECORDINGS // GROUP
        delays, phases = np.empty(groups), np.empty(groups)
        total = np.zeros(sets, np.complex128)
        start = time.monotonic()
        iq.send(packet)
        for i in range(RECORDINGS):
            reply = iq.reply(sets)
            if i + 1 < RECORDINGS:
                iq.send(packet)
            total += reply
            if (i + 1) % GROUP == 0:
                delays[i // GROUP], phases[i // GROUP] = measure(total / GROUP, pulse_spectrum, n)
                total[:] = 0
        seconds = time.monotonic() - start

        iq.stream_tx(False)
        iq.stream_duplex(False)
    return delays, phases, seconds


def server_loopdelay(radio, frequency):
    """The radio server's own loopdelay at `frequency`, for comparison: its
    TX1 to RX1 test's delay in samples and its standard error."""
    radio.request("slot_linux", slot=1, port=6001)             # loopdelay measures through slot 1
    try:
        reply = radio.request("loopdelay", rx_gain_mdb=RX_GAIN * 1000, tx_gain_mdb=TX_GAIN * 1000,
                              hz=int(frequency), packets=RECORDINGS, duration_ms=60000)
    finally:
        radio.request("slot_off", slot=1)
    test = next(t for t in reply.results if t.config.startswith("TX1->RX1"))
    channel = test.channels[0]
    return channel.delay_sets, channel.standard_error_sets


def micrometres(samples):
    """A time in samples as the distance light travels in it, in um."""
    return samples / RATE * SPEED_OF_LIGHT * 1e6


def main():
    """Measures at every carrier, prints the figures, draws the plots."""
    parser = argparse.ArgumentParser(description="TX1 to RX1's delay from 10 000 replies at three carriers")
    parser.add_argument("--board", help="the board's address (default: this board's own socket)")
    parser.add_argument("--output", default=".", help="where the plots go (default: here)")
    args = parser.parse_args()

    results = {}
    with Board.connect(args.board) as board, Radio(board) as radio:
        # The radio: one channel each way, the rate, the bandwidth, the gains.
        radio.init("1r1t", rx=1, tx=1)
        radio.rx.rate = radio.tx.rate = RATE
        radio.rx.bandwidth = radio.tx.bandwidth = 0.6 * RATE
        radio.tx.gain, radio.rx.gain = TX_GAIN, RX_GAIN

        for frequency in FREQUENCIES:
            # Our own 10 000 measurements, then the server's.
            delays, phases, seconds = record(radio, frequency)
            server_delay, server_error = server_loopdelay(radio, frequency)
            results[frequency] = delays, phases

            # The figures: the mean, its precision, the spread of one group.
            spread = np.std(delays, ddof=1)                       # one group of GROUP replies
            error = spread / np.sqrt(len(delays))                 # the mean of all RECORDINGS
            phase_spread = np.std(np.unwrap(np.radians(phases)), ddof=1)
            wavelength = SPEED_OF_LIGHT / frequency
            print(f"{frequency / 1e9:.1f} GHz: {RECORDINGS} replies in {seconds:.1f} s "
                  f"({RECORDINGS / seconds:.0f} a second), {len(delays)} groups of {GROUP}")
            print(f"  delay {np.mean(delays):.5f} samples = {np.mean(delays) / RATE * 1e9:.3f} ns; "
                  f"one group's spread {micrometres(spread):.0f} um, the mean's precision "
                  f"{micrometres(error):.0f} um")
            print(f"  phase spread {np.degrees(phase_spread):.2f} deg = "
                  f"{phase_spread / (2 * np.pi) * wavelength * 1e6:.0f} um at a wavelength of "
                  f"{wavelength * 100:.1f} cm")
            print(f"  the server's loopdelay: {server_delay:.5f} samples, precision "
                  f"{micrometres(server_error):.0f} um")

    draw(results, args.output)


def draw(results, output):
    """Two plots into `output`: the delays' and the phases' spread around
    their mean, each as a distance in um. Without matplotlib (a computer's
    ZeSDR environment has none) the figures above are all there is."""
    # matplotlib, drawing into files: no screen is needed on the board.
    try:
        import matplotlib
        matplotlib.use("Agg")
        import matplotlib.pyplot as plt
    except ImportError:
        print("no plots: matplotlib is missing (the board's notebooks have it)")
        return

    # The delays: each recording's deviation from the mean, as a distance.
    fig, ax = plt.subplots(figsize=(9, 4))
    for frequency, (delays, _) in results.items():
        ax.hist(micrometres(delays - delays.mean()), bins=20, histtype="step",
                label=f"{frequency / 1e9:.1f} GHz (spread {micrometres(delays.std(ddof=1)):.0f} um)")
    ax.set(xlabel="deviation from the mean delay, as a distance (um)", ylabel="groups",
           title=f"TX1 to RX1: {RECORDINGS} replies at each carrier, {GROUP} averaged per group")
    ax.legend()
    ax.grid(alpha=0.3)
    fig.tight_layout()
    fig.savefig(f"{output}/delay_um.png", dpi=110)

    # The phases: one panel per carrier, the distance below, degrees above.
    fig, axes = plt.subplots(1, len(results), figsize=(12, 4))
    for ax, (frequency, (_, phases)) in zip(axes, results.items()):
        wavelength_um = SPEED_OF_LIGHT / frequency * 1e6
        unwrapped = np.degrees(np.unwrap(np.radians(phases)))
        deviation_um = (unwrapped - unwrapped.mean()) / 360 * wavelength_um
        ax.hist(deviation_um, bins=20, color="tab:blue")
        ax.set(xlabel="phase deviation, as a distance (um)", ylabel="groups",
               title=f"{frequency / 1e9:.1f} GHz: spread {deviation_um.std(ddof=1):.0f} um")
        top = ax.secondary_xaxis("top", functions=(lambda um, w=wavelength_um: um / w * 360,
                                                   lambda deg, w=wavelength_um: deg / 360 * w))
        top.set_xlabel("degrees")
        ax.grid(alpha=0.3)
    fig.tight_layout()
    fig.savefig(f"{output}/phase_um.png", dpi=110)
    print(f"plots: {output}/delay_um.png, {output}/phase_um.png")


if __name__ == "__main__":
    main()
