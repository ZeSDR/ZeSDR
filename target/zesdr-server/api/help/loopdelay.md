# NAME

loopdelay - the delay from a sample sent to the same sample received

## SYNOPSIS

```
loopdelay RXGAIN TXGAIN FREQ [internal] [packets N] [duration_ms D]
loopdelay RXGAIN TXGAIN sweep [STEP] [internal] [packets N] [duration_ms D]
loopdelay RXGAIN TXGAIN [internal] [packets N] [duration_ms D]
```

## DESCRIPTION

`loopdelay` measures the delay from a sample sent to the same sample received,
in sample sets and in ns, to a fraction of a set, in every configuration of the
data port: TX1 to RX1 and TX2 to RX2 each alone in 1R1T at 61.44 MSPS, and both
pairs at once in 2R2T at 30.72 MSPS. Each configuration at a carrier is a test:
the chip is set up from `init` and `tune`, both LOs at the carrier, RXGAIN and
TXGAIN, both RF bandwidths 0.6 of the rate, and `internal` switches the chip's
digital loopback on in place of the RF path.

A test sends one packet again and again over slot 1 bound for Linux
(`slot 1 linux PORT` first), each holding a Hamming-windowed sinc pulse in one
sideband at half of full scale, played at once, as many in flight as the
board's transmit ring has room for. The reply to each, the samples received
at the instants the packet was played, is matched to its packet by its sample
counter and added into a coherent sum, in 20 batches, until N replies are
summed. The delay is the peak of the sum's correlation with the pulse, the
window's mean taken out first, refined to 0.0001 of a set; a least-squares
fit of the sum gives the gain, the phase, the SNR, the image, the IQ
imbalance (referred to the transmitter), the DC and, in 2R2T, the other
channel's stray. A sum whose correlation has no clear peak holds no pulse and
measures nothing. The batches' delays
give the delay's standard error and spread; they are fitted after the run, on
every core of the board. A client may ask for other batches, a reply a batch
at most, and for each channel's finished data: each batch's delay and phase,
the first reply, the mean of all and the mean's correlation with the pulse
(the request's `batches` and `data`); the command line asks for neither.

Each test's figures are written as it ends, a line with `log` `loopdelay` in
front of the reply. A run in which no reply was measured (slot 1 bound
elsewhere, the loop open) fails with -61 after its tests' lines. Afterwards,
after a failure or Ctrl-C too, the chip is as the command found it: its mode,
its tuning and settings, the stream, transmit and the directions, but for the
chip's test generator, its digital loopback and a tone, which is left off.
Needs control of the radio; a long request, with its progress after each of a
test's batches, which Ctrl-C cancels. Without D a test runs until its replies
are summed, so that a run whose loop returns nothing runs until Ctrl-C.

## ARGUMENTS

- *RXGAIN*: the receive gain, -100 to 100 in whole dB; no default.
- *TXGAIN*: the transmit gain, -89.75 to 0 dB in quarters; no default.
- *FREQ*: the one carrier, 70M to 6G Hz, with `k`, `M` or `G`; without it, and
  with `sweep`, every carrier from 70 MHz to 6 GHz STEP apart.
- *STEP*: the sweep's step, 1M to 6G Hz; 100M without it.
- *N*: the replies a test sums, 1 to 1000000; 10000 without it.
- *D*: a test's longest time, 1 to 60000 ms; none without it.

## EXAMPLES

Each test's line comes as the test ends, the reply after the last. The lines
below leave out every figure of the measurement (the delays, the fit's
figures, the times); the command writes every field.

```
$ zesdr --json -i
slot 1 linux 6001
{"res":0,"cmd":"slot","slot":1,"bound":"linux","port":6001,"remote":"192.0.2.1","remote_port":6001,"remote_mac":"00:00:00:00:00:00"}
loopdelay 0 -10 2.4G internal packets 1000
{"log":"loopdelay","freq_hz":2400000000,"config":"TX1->RX1 1R1T","path":"internal","rate_hz":61440000,"sets":485,"duration_ms":0,"packets":1000,"lost":0,"channels":[{"rx":1,"measured":1000,"batches":20}],"summed":1000,"end":"done","batches":20}
{"log":"loopdelay","freq_hz":2400000000,"config":"TX2->RX2 1R1T","path":"internal","rate_hz":61440000,"sets":485,"duration_ms":0,"packets":1000,"lost":0,"channels":[{"rx":2,"measured":1000,"batches":20}],"summed":1000,"end":"done","batches":20}
{"log":"loopdelay","freq_hz":2400000000,"config":"TX1+TX2->RX1+RX2 2R2T","path":"internal","rate_hz":30720000,"sets":242,"duration_ms":0,"packets":1000,"lost":0,"channels":[{"rx":1,"measured":1000,"batches":20},{"rx":2,"measured":1000,"batches":20}],"summed":1000,"end":"done","batches":20}
{"res":0,"cmd":"loopdelay","part":"AD9361","first_hz":2400000000,"last_hz":2400000000,"step_hz":0,"frequencies":1,"tests":3,"packets":3000,"duration_ms":0,"path":"internal","results":[{"freq_hz":2400000000,"config":"TX1->RX1 1R1T","path":"internal","rate_hz":61440000,"sets":485,"duration_ms":0,"packets":1000,"lost":0,"channels":[{"rx":1,"measured":1000,"batches":20}],"summed":1000,"end":"done","batches":20},{"freq_hz":2400000000,"config":"TX2->RX2 1R1T","path":"internal","rate_hz":61440000,"sets":485,"duration_ms":0,"packets":1000,"lost":0,"channels":[{"rx":2,"measured":1000,"batches":20}],"summed":1000,"end":"done","batches":20},{"freq_hz":2400000000,"config":"TX1+TX2->RX1+RX2 2R2T","path":"internal","rate_hz":30720000,"sets":242,"duration_ms":0,"packets":1000,"lost":0,"channels":[{"rx":1,"measured":1000,"batches":20},{"rx":2,"measured":1000,"batches":20}],"summed":1000,"end":"done","batches":20}],"summed":3000,"packets_per_test":1000}
```

## SEE ALSO

- `slot`
- `loopback`
- `init`
- `tune`
