# NAME

tone - the chip's test tone into its transmit or its receive path

## SYNOPSIS

```
tone tx|rx FRACTION LEVEL [CHANNELS]
tone off
```

## DESCRIPTION

`tone tx` puts the chip's test tone into its transmit path, `tone rx` into its
receive path, at FRACTION 32nds of the sample rate, LEVEL dB below full scale,
on CHANNELS. `tone off` switches it off.

The chip has one test generator: a tone replaces its test pattern (`prbs`) and
the other way round. Each form needs `init`, and control of the radio.

## ARGUMENTS

- *FRACTION*: the tone's frequency, 1 to 4 32nds of the sample rate.
- *LEVEL*: 0, 6, 12 or 18 dB below full scale.
- *CHANNELS*: a bit each, 1 to 3: 1 channel 1, 2 channel 2, 3 both; both
  without it.

## EXAMPLES

```
$ zesdr --json -i
tone rx 2 6 1
{"res":0,"cmd":"tone","tone":"rx","fraction":2,"level_db":6,"channels":1}
tone off
{"res":0,"cmd":"tone","tone":"off"}
```

## SEE ALSO

- `loopback`
- `prbs`
- `stream`
