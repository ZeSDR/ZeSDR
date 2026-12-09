# Power Measurements: the PlutoSky R2 and the AntSDR E200

What each board draws from its 5 V supply from the moment it is switched on: through the boot,
the radio server's start and a GNSS take of the upper L band started as early as the board
allows, recorded for 10 s through three downmixers at 909 Mbit/s on the wire.

## From 61.44 MHz to one gigabit: the downmixers

[![The receiver's 61.44 MHz around 1582.44 MHz with the upper L band's signals, and the three downmixers' bands, 26.88 MHz in all, side by side, each joined to its place in the wide band](images/power-measurements/downmixing.png)](images/power-measurements/downmixing.png?raw=true)

The signals' shapes are drawn, not measured; the bands and their rates are those of the shipped
take, `downmixer-gnss-l1.toml`.

The radio samples 61.44 MHz of spectrum around 1582.44 MHz: 61.44 million complex samples a
second, each a 16-bit I and a 16-bit Q, 1966 Mbit/s. That is about twice what a gigabit
Ethernet link carries, so the whole band cannot leave the board as it is sampled.

The upper L band's satellites fill only parts of it: BeiDou B1I around 1561.1 MHz; GPS L1,
Galileo E1 and BeiDou B1C around 1575.42 MHz; GLONASS' channels from 1598 to 1606 MHz. Between
them lies spectrum that none of these signals use. Three downmixers in the FPGA each take one of
the parts out of the full stream: they shift it to zero, filter it, and keep every 16th, 8th or
4th sample, a band 3.84, 7.68 and 15.36 MHz wide. Together that is 26.88 MHz, 44 % of the
61.44: 26.88 million samples a second, 860 Mbit/s of samples, 909 Mbit/s on the wire with the
packets' headers, within the gigabit link.

Nothing of the three bands is lost on the way: every sample is sent, at its full 16 bits, and
the stream's counter shows that none is missing. What is left out is the empty spectrum between
the bands, not part of a signal. Each downmixer's filter shapes its band: flat in the middle,
where any alias lies 64 dB down across a quarter of the band's sample rate, and rolling off
towards its edges.

## How it was measured

Both boards ran ZeSDR's release 0.1 from their QSPI flash, the radio server's card in the slot.
Each was fed at 5.00 V by a supply that measures its own output, 50 000 times a second, and
whose output the recording switched on itself; the board's serial console was read beside it,
each line dated as its first character arrived. One recording per board, on 2026-12-11:

1. the board without power for 5 s, the recording started, the supply switched on 0.1 s into it;
2. the computer asking the board's radio server for a connection, every 50 ms, from the
   switch-on;
3. the moment the server answered, `zesdr-play` started the take, the downmixers' L1 settings
   that ZeSDR ships, cut to 10 s:

```sh
printf '[take]\nseconds = 10\n' > take-10s.toml
zesdr-play -d zesdr-XXXX.local -c downmixer-gnss-l1.toml -c take-10s.toml -p l1
```

The take sets the radio up as one RX channel at 61.44 MSPS around 1582.44 MHz and three
downmixers: BeiDou B1I (decimation 16, 3.84 MSPS), GPS L1, Galileo E1 and BeiDou B1C
(decimation 8, 7.68 MSPS) and GLONASS L1 (decimation 4, 15.36 MSPS), 16-bit I and Q, 739 328
packets in 10 s, 909 Mbit/s on the wire. No board lost a packet. The receiving computer's own
socket dropped some when its receive buffer was left at its default (`zesdr-play` says so, and
how to raise it): that is the computer's limit, not the board's.

Times below are from the switch-on. The take's 10 s are placed on the recording by the time
`zesdr-play` received its first packet.

## At a glance

| | PlutoSky R2 | AntSDR E200 |
|---|---:|---:|
| The loader, before the FPGA is configured | 3.66 W | 1.42 W |
| The FPGA configured | at 0.26 s, +1.33 W | at 0.16 s, +0.41 W |
| From the configured FPGA to Linux's shell | 5.21 W | 1.86 W |
| Linux's shell on the console | 1.00 s | 0.74 s |
| Energy from the switch-on to the shell | 4.8 J | 1.3 J |
| The radio server answers | 7.40 s | 8.71 s |
| The take's first packet | 10.73 s | 12.15 s |
| The take, 10 s at 909 Mbit/s | 5.76 W | 2.39 W |
| The take, its 1 ms means | 5.46 to 6.25 W | 2.37 to 2.90 W |
| Energy of the take | 57.6 J | 23.9 J |
| Bytes on the wire in the take, of them samples | 1.137 GB, 1.088 GB | 1.136 GB, 1.088 GB |
| Energy per GByte on the wire | 50.6 J | 21.1 J |
| The same above idle | 8.7 J | 6.9 J |
| Energy per bit on the wire | 6.3 nJ | 2.6 nJ |
| Idle, the radio switched off by its server | 4.76 W | 1.61 W |
| The take above idle | +1.00 W | +0.78 W |

## Both boards on one scale

The first chart's time axis is broken: on the left the first 1.5 s from the switch-on, on the
right one second from the middle of the take, both at the same scale, so that one second is as
wide on either side. The second shows the whole recording.

[![Both boards' power through the first 1.5 s and the take's middle second, on one power scale and one time scale](images/power-measurements/both-boards.png)](images/power-measurements/both-boards.png?raw=true)

[![Both boards' power through the whole recording of 40 s: the boot, the radio server's start, the lease, the 10 s take and the idle board after it](images/power-measurements/whole-recording.png)](images/power-measurements/whole-recording.png?raw=true)

## What the recordings show

**The boot is short on both boards and follows the same steps.** The power rises within
20 ms of the switch-on, the loader runs, and the FPGA's configuration is one clear step: at
0.16 s on the E200 and at 0.26 s on the R2. The loader then copies Linux's image from the flash
(the R2's console: 5.6 MB in 253 ms), and Linux reaches its shell 0.74 s (E200) and 1.00 s (R2)
after the switch-on. By then the E200 has used 1.3 J and the R2 4.8 J.

**From the shell to the first sample takes most of the time, and is the same on both.** The
board's own services are up at 3.2 to 3.3 s, the card is mounted and its script starts the
radio server, which powers the AD9361 up once and switches it off again before it serves: it
answers at 7.40 s on the R2 and 8.71 s on the E200. A take then needs 3.3 to 3.4 s more on both
boards: the lease, the chip's power-up and its tuning of the data port, the radio set up. The
first sample of a GNSS take arrives 10.7 s (R2) and 12.2 s (E200) after the switch-on; the
peaks of 6.2 W and 2.8 W just before it are the chip's power-up and tuning, not the stream.

**The stream costs next to nothing; the radio receiving does.** In the second before the
first packet, with the radio already receiving, the R2 drew 5.67 W and the E200 2.43 W; during
the take 5.76 W and 2.39 W. The three downmixers and 909 Mbit/s through the FPGA onto the wire
change the power by less than 0.1 W on either board. The take costs 1.00 W (R2) and 0.78 W
(E200) above the idle board, nearly all of it the AD9361 receiving at 61.44 MSPS.

**The boards differ by what they draw before ZeSDR does anything.** Before the FPGA is
configured the R2 already draws 2.24 W more than the E200, and the configuration adds 1.33 W on
the R2 against 0.41 W on the E200. Idle, with the radio switched off, the R2 draws 4.76 W and the
E200 1.61 W, three times less; in the take 5.76 W against 2.39 W. The difference is the R2's
board: the same gateware, Linux and radio server run on both, and the radio's own cost is
alike. A GByte on the wire (10^9 bytes, the frames' headers included) costs the E200 21.1 J and
the R2 50.6 J; above the idle board, what the take itself adds, 6.9 J and 8.7 J.

**Where the idle power goes.** Measured later on the same day, on both boards alike: the
released image 0.1 from the flash, no microSD card, each board fed through its console port.
Each part was switched or unplugged on the running board, the power read before and after.

| Part | PlutoSky R2 | AntSDR E200 |
|---|---|---|
| The fan on the board's 5 V | 1.00 W | none |
| The FPGA's configured design | 0.61 W | 0.54 W |
| The Ethernet link at 1 Gbit/s | none: unplugged, +0.01 W | none: unplugged, +0.02 W |
| The USB chip of the console port | 0.28 W (FT2232H) | inside the total, not separable |
| The second USB port | none | none |
| The microSD card and the radio server | 0.03 W | 0.02 W |
| Idle, without the fan | 3.78 W | 1.57 W |
| Idle, the FPGA's configuration cleared | 3.17 W | 1.03 W |

Both boards answer every switch alike; the R2's 2.1 W more lie in the last row, in the board's
own parts, which draw it whatever the software does: 0.28 W are its console's USB chip, about
0.45 W are there from the switch-on, before any software runs, and the rest is not traced yet.
The recordings above were taken with the R2's fan running: 1.00 W of each of the R2's figures
there is the fan's.

**What that means for a supply or a battery.** Both boards stay far within a 5 V supply of
2 A: the highest 1 ms mean in the whole recording was 6.25 W on the R2 (1.25 A) and 2.90 W on
the E200 (0.58 A). A battery of 10 Wh keeps the E200 recording GNSS L1 for about 4 hours, the
R2 for about 1.7 hours.

**After the take.** The E200 returns to its idle power as soon as the lease ends. The R2 stays
about 0.17 W above its idle for 14 s after the take, then drops to it; the cause is not traced
yet.
