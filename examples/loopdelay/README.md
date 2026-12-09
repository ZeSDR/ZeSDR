# loopdelay: how long does a sample take from TX1 to RX1?

A cable joins the board's transmitter TX1 to its receiver RX1. This program sends a short pulse out
of TX1 and finds it again in what RX1 received: 10 000 replies at each of three carriers, 1.5, 3
and 6 GHz, measured in 100 groups. It answers two questions:

- **How long is the loop?** The time a sample needs through the chip, the cable and back, to a small
  fraction of one sample.
- **How precisely can we know it?** Expressed as the distance light travels in that uncertainty,
  in micrometres.

Everything is in one file, [`loopdelay.py`](loopdelay.py), written to be read from top to bottom.

## What you need

- A ZeSDR board with TX1 joined to RX1 by a cable **through an attenuator** (10 dB or more): RX1
  takes at most +2.5 dBm. The program transmits at TX1's gain of -40 dB.
- The radio server's Python client, `zesdr_client`, and NumPy; matplotlib for the plots.

## How it works

1. **Full duplex.** The radio plays a packet of samples on TX1 and, for that packet, sends back
   what RX1 received at exactly the same sample instants. In the reply, the pulse appears shifted
   by the loop's delay.
2. **The pulse** is a short chirp: a tone sweeping from -1/4 to +1/4 of the sample rate in 128
   samples, with soft edges (a Hamming window). Its sharp autocorrelation makes the shift easy to
   find.
3. **Cross-correlation.** Multiplying the reply's spectrum by the pulse's conjugated spectrum and
   transforming back gives a peak where the pulse is. The program looks at it 8 times finer than a
   sample and fits a parabola through the highest point and its neighbours, to a fraction of a
   sample. The peak's complex value also gives the **phase** of the carrier that came back.
4. **Averaging.** One reply is noisy. Adding N replies before measuring makes the noise about √N
   times smaller, and adding costs one addition per reply, while measuring costs two FFTs. So the
   program adds the replies in **groups of 100** and measures each group's average: 100
   measurements per carrier, each about 10 times more precise than one reply, and their mean
   about 100 times more precise.
5. **Pipelining.** The next packet leaves before the last reply is worked on: one packet is
   always on its way while the program adds a reply.
6. **For comparison**, the program also asks the radio server's own `loopdelay` request for the
   same measurement (`zesdr loopdelay`), which does all of this inside the server.

## From time to micrometres

One sample at 61.44 MSPS lasts 16.3 ns; light travels 4.9 m in that time. A delay's uncertainty
is shown as the distance light travels in it:

    distance = time × c,   c = 299 792 458 m/s,   so 1 ps ↔ 300 µm

The carrier's phase is an even finer ruler: it turns by 360° for every wavelength the path
grows, 20 cm at 1.5 GHz, 10 cm at 3 GHz, 5 cm at 6 GHz:

    distance = phase / 360° × wavelength,   so at 6 GHz 1° ↔ 139 µm

## Running it

From a computer in ZeSDR's Python environment:

```sh
python3 examples/loopdelay/loopdelay.py --board zesdr-XXXX.local --output /tmp
```

It prints, for each carrier, the time the 10 000 replies took, the mean delay in samples and
nanoseconds, the spread of one group and the precision of the mean in micrometres, the phase's
spread, and the server's `loopdelay` for comparison. It draws two plots into `--output`:

- `delay_um.png`: the groups' delays around their mean, the x axis in micrometres, one curve per
  carrier.
- `phase_um.png`: the groups' phases at each carrier, the x axis in micrometres, degrees on top.

## A run on a board

One run of this program, as it printed and drew it: a PlutoSky R2, TX1 joined to RX1 and TX2 to RX2
each through its own 10 dB attenuator, TX1 at -40 dB and RX1 at 10 dB, the program on the board
itself, on 2026-12-11. It is one run of this example, not a measurement of the board.

| Carrier | 10 000 replies took | Mean delay | One group's spread | The mean's precision | Phase spread of one group | The server's `loopdelay` |
|---|---|---|---|---|---|---|
| 1.5 GHz | 50.8 s (197 a second) | 44.07855 samples, 717.424 ns | 2 105 µm | 211 µm | 0.27°, 152 µm | 44.22257 samples, ± 350 µm |
| 3.0 GHz | 50.3 s (199 a second) | 44.08932 samples, 717.600 ns | 5 757 µm | 576 µm | 0.32°, 89 µm | 44.23189 samples, ± 2 170 µm |
| 6.0 GHz | 50.1 s (200 a second) | 44.13668 samples, 718.370 ns | 17 136 µm | 1 714 µm | 0.33°, 46 µm | 44.27356 samples, ± 5 672 µm |

The whole run, the server's three `loopdelay` requests included, took 3 min 45 s.

![The 100 groups' delays around their mean at 1.5, 3 and 6 GHz, on a micrometre axis: the narrowest at 1.5 GHz, about ±5 mm; the widest at 6 GHz, about ±40 mm](images/delay_um.png)

![The 100 groups' phases at each carrier as a distance, degrees on top: about ±300 µm at 1.5 GHz, ±200 µm at 3 GHz, ±100 µm at 6 GHz](images/phase_um.png)

How to read it:

- **The delay gets less precise as the carrier rises** in this run: less signal arrived at 6 GHz
  (see the transmitters, below), so each reply was noisier.
- **The phase gets finer as the carrier rises:** a degree is a shorter distance at a shorter
  wavelength, and the phase's spread stayed about a third of a degree, so at 6 GHz one group's
  phase pinned the path to 46 µm, and the mean of 100 groups to about a tenth of that.
- **The program's mean delay and the server's differ by about 0.14 samples:** they send different
  pulses (a chirp here, the C program's sinc in the server) and look at them differently, and the
  delay includes the chip's filters, which treat the two pulses differently. What stays the same
  from carrier to carrier is the point.

## Good to know

- **The boards' transmitters differ.** The AntSDR E200 has an amplifier on TX1 alone, switched on
  while the stream transmits; TX2 has none. The PlutoSky R2 has an amplifier on both TX1 and TX2,
  always on. TX1 is amplified on both, so -40 dB with a 10 dB attenuator keeps RX1 far below its
  limit on either; the amplifier's gain falls towards 6 GHz, so less signal arrives there.
- **Where the time goes.** The program prints the replies a second it reached. The radio
  server's own `loopdelay` does the same work in Go, inside the server.
- **The mean delay** includes the chip's filters and the data port's latency, not only the cable:
  what this program shows is how well it can be known, not what the cable alone is.
