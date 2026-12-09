# NAME

downmix - the four downmixers: a band each, moved to 0 Hz and decimated

## SYNOPSIS

```
downmix
downmix N rx1|rx2 FREQ DECIMATION
downmix N off
```

## DESCRIPTION

The gateware's four downmixers each take RX1 or RX2, move a band to 0 Hz,
decimate it by 4, 8, 16 or 32 and send it as 16-bit samples, the four streams
together in frames on slot 2. A band's centre is a step of the receive sample
rate / 1024 from the receive LO: 60 kHz at 61.44 MSPS.

`downmix N rx1|rx2 FREQ DECIMATION` sets downmixer N to the band around FREQ
Hz from the receive LO, negative below it, rounded to a step, on that channel,
decimated by DECIMATION. The gateware applies the settings of all four
together, at a multiple of 1024 samples between packets. `downmix N off`
switches downmixer N off. Both need `init` and control of the radio, and slot
2 bound for the frames to go anywhere. `downmix` reads the four; without the
driver (after `reset`) a downmixer's step `k` alone, no Hz; a read needs no
control. The end of the lease switches all four off.

Refused: a frequency beyond half the sample rate or without the driver, a
channel the chip does not receive in 1R1T.

## ARGUMENTS

- *N*: the downmixer, 0 to 3.
- *rx1*, *rx2*: the receive channel.
- *FREQ*: the band's centre from the receive LO in Hz, with a fraction and a
  suffix `k`, `M` or `G` allowed, negative below the LO (`7.68M`, `-12M`);
  within half the sample rate.
- *DECIMATION*: 4, 8, 16 or 32.

## EXAMPLES

```
$ zesdr --json -i
downmix 0 rx1 7.68M 16
{"res":0,"cmd":"downmix","downmixers":[{"downmixer":0,"channel":"rx1","decimation":16,"k":128,"frequency":7680000,"rate":3840000},{"downmixer":1,"channel":"rx1","decimation":0,"k":0,"frequency":0,"rate":0},{"downmixer":2,"channel":"rx1","decimation":0,"k":0,"frequency":0,"rate":0},{"downmixer":3,"channel":"rx1","decimation":0,"k":0,"frequency":0,"rate":0}],"slot":2,"frames":46,"packets":0,"dropped":0}
downmix 0 off
{"res":0,"cmd":"downmix","downmixers":[{"downmixer":0,"channel":"rx1","decimation":0,"k":128,"frequency":7680000,"rate":0},{"downmixer":1,"channel":"rx1","decimation":0,"k":0,"frequency":0,"rate":0},{"downmixer":2,"channel":"rx1","decimation":0,"k":0,"frequency":0,"rate":0},{"downmixer":3,"channel":"rx1","decimation":0,"k":0,"frequency":0,"rate":0}],"slot":2,"frames":0,"packets":0,"dropped":0}
```

## SEE ALSO

- `slot`
- `rx`
- `net`
