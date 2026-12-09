# NAME

tx - the transmitter's LO, sample rate, RF bandwidth and gain

## SYNOPSIS

```
tx lo [HZ]
tx rate [HZ]
tx bandwidth [HZ]
tx gain [DB [CHANNEL]]
```

## DESCRIPTION

Reads one setting of the transmitter, or sets it and answers what the chip
then reports. Each needs `init`. A read needs no control, but the radio must be
on, held by someone; a setting needs control.

Setting the rate stops a running scan of the spectrum engine. The gain is the
attenuation of both channels, or of the one *CHANNEL* names: on the E200, TX1
passes the board's amplifier and TX2 has none, so a lower gain on TX1 brings
both out alike. Setting the LO, the rate or the bandwidth with
transmit off powers the transmit synthesizer for that command alone; the LO
asks for a lock at its new frequency only.

## ARGUMENTS

- *HZ*: a frequency in Hz, with a fraction and a suffix `k`, `M` or `G`
  allowed (`2.4G`, `30.72M`). The LO from 70 MHz to 6 GHz (AD9363: 325 MHz
  to 3.8 GHz), the rate as the data port's mode allows (up to 61.44 MSPS in
  both), the bandwidth as the chip allows it; a value the
  chip does not take is refused. A rate refused leaves the rate in force; a
  rate that fails once the chip has taken it is undone, and the reply says
  whether the rate before was restored.
- *DB*: the gain, an attenuation: 0 to -89.75 dB in steps of 0.25.
- *CHANNEL*: 1 or 2, the transmit channel whose gain alone is set: either in
  2R2T, the one `init` chose in 1R1T. Without it every channel's.

Without a value the setting is read.

## EXAMPLES

```
$ zesdr --json -i
tx lo 2.4G
{"res":0,"cmd":"tx","setting":"lo","lo_hz":2400000000,"gain_mdb":[]}
tx gain -10.25
{"res":0,"cmd":"tx","setting":"gain","gain_mdb":[-10250,-10250]}
tx gain -25.25 1
{"res":0,"cmd":"tx","setting":"gain","gain_mdb":[-25250,-10250]}
```

## SEE ALSO

- `rx`
- `init`
- `enable`
