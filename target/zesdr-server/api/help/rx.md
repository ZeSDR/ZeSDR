# NAME

rx - the receiver's LO, sample rate, RF bandwidth and gain

## SYNOPSIS

```
rx lo [HZ]
rx rate [HZ]
rx bandwidth [HZ]
rx gain [DB [CHANNEL]]
```

## DESCRIPTION

Reads one setting of the receiver, or sets it and answers what the chip then
reports. Each needs `init`. A read needs no control, but the radio must be
on, held by someone; a setting needs control.

Setting the LO or the rate stops a running scan of the spectrum engine, and
setting the LO leaves the fast-lock mode of `fastlock`. The gain is the gain of
both channels, or of the one *CHANNEL* names, in manual gain control, which
`init` selects. The chip takes a
gain only while it receives: with receive off, `rx gain DB` switches receive on
for the write and off again, and a read reports the gain it last received with.

## ARGUMENTS

- *HZ*: a frequency in Hz, with a fraction and a suffix `k`, `M` or `G`
  allowed (`2.4G`, `30.72M`). The LO from 70 MHz to 6 GHz (AD9363: 325 MHz
  to 3.8 GHz), the rate from 2.083334 MSPS as the board's data port allows it
  in the mode (`info`'s `rate_max_1r1t_hz` and `rate_max_2r2t_hz`: 61.44 MSPS
  in both), the bandwidth as the chip allows it. A rate beyond a limit is
  refused (-22) naming it, before anything is written; another value the chip
  does not take is refused too. A rate refused leaves the rate in force; a
  rate that fails once the chip has taken it is undone, and the reply says
  whether the rate before was restored.
- *DB*: the gain in whole dB, -100 to 100 here and within the chip's range at
  the LO.
- *CHANNEL*: 1 or 2, the receive channel whose gain alone is set: either in
  2R2T, the one `init` chose in 1R1T. Without it every channel's.

Without a value the setting is read.

## EXAMPLES

```
$ zesdr --json -i
rx lo 1575.42M
{"res":0,"cmd":"rx","setting":"lo","lo_hz":1575420000,"gain_mdb":[]}
rx gain 40
{"res":0,"cmd":"rx","setting":"gain","gain_mdb":[40000,40000]}
rx gain 55 2
{"res":0,"cmd":"rx","setting":"gain","gain_mdb":[40000,55000]}
```

## SEE ALSO

- `tx`
- `init`
- `enable`
- `spectrum`
