# NAME

wav - WAV files sent and received over the IQ stream

## SYNOPSIS

```
wav tx FILE [CHANNELS] [at COUNTER] [settle US]
wav rx FILE SETS [CHANNELS] [settle US] [rate HZ]
wav duplex TXFILE RXFILE [TXCHANNELS [RXCHANNELS]] [at COUNTER] [settle US] [rate HZ]
```

## DESCRIPTION

`wav` sends and receives samples as WAV files over slot 1 bound for Linux on
the board (`slot 1 linux PORT` first). A file is 16-bit PCM with 2 channels
(I1, Q1) or 4 (I1, Q1, I2, Q2), the samples the stream's 12 bits at the top
of 16 bits. The command line reads the file to send and sends its bytes; it
writes a received file on this computer, made new: a FILE that exists is
refused before anything is sent, and again if it appears while the command
runs. The reply's line names the file written.

`wav tx` sends FILE, its first set for the sample counter COUNTER and the
others following on, or at once without it. `wav rx` receives the first SETS
sets of CHANNELS that come into FILE. `wav duplex` sends TXFILE as `wav tx`
does and receives into RXFILE as many sets, each packet at the counter of the
one sent, so that set n of RXFILE was received at the instant set n of TXFILE
was sent.

Before anything goes out, the chip's directions the command needs are switched
on and given US microseconds to settle; they stay on afterwards. A run that
transmits answers by what the gateware did with its packets: -11 when a
COUNTER had already passed, -5 naming the count for packets not played. Sets
that do not arrive are an error, -110. Each needs `init` and control of the
radio; a long request, with its progress, which Ctrl-C cancels.

## ARGUMENTS

- *FILE*, *TXFILE*: the WAV file to send: 1 to 1048576 sets, 16 MiB at most
  with the request.
- *FILE*, *RXFILE*: the WAV file to make; refused when it exists.
- *SETS*: the sets to receive, 1 to 1048576.
- *CHANNELS*, *TXCHANNELS*, *RXCHANNELS*: a bit each, 1 to 3. Transmit's as
  many as its file holds, by default as it holds; receive's 1 by default,
  RXCHANNELS transmit's by default.
- *COUNTER*: the first set's sample counter, at most 10 s of the sample rate
  ahead; at once without it.
- *US*: the settling, 0 to 2000000 microseconds; 10000 without it.
- *HZ*: the rate a written file's header states, 1 to 536870911, with `k`,
  `M` or `G` (`48k`); the sample rate without it. The samples are not resampled.

## EXAMPLES

```
$ zesdr --json -i
slot 1 linux 6001
{"res":0,"cmd":"slot","slot":1,"bound":"linux","port":6001,"remote":"192.0.2.1","remote_port":6001,"remote_mac":"00:00:00:00:00:00"}
wav rx take.wav 600 1
{"res":0,"cmd":"wav","counter":1228800,"sets":600,"tx_channels":0,"rx_channels":1,"rate_hz":61440000,"settle_us":10000,"tx_packets":0,"rx_packets":2,"gaps":0,"file":"take.wav"}
wav tx take.wav 1 settle 0
{"res":0,"cmd":"wav","counter":0,"sets":600,"tx_channels":1,"rx_channels":0,"rate_hz":61440000,"settle_us":0,"tx_packets":2,"rx_packets":0,"gaps":0}
```

## SEE ALSO

- `stream`
- `slot`
- `init`
