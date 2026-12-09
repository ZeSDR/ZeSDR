# NAME

tune - the data port's delays and receive tap tuned to the centre of their eye

## SYNOPSIS

```
tune [WORDS]
```

## DESCRIPTION

Tunes the delays of the data port in the chip, both directions, and the
gateware's receive tap: at three clock rates it sweeps the clock and data delays
(the chip's registers 0x006 and 0x007), testing WORDS words a point, and keeps
the delays at the centre of the eye that passes. Receive is tuned in three
sweeps: the gateware's 32 receive taps with the chip's delays at 0, the chip's
delays at the tap chosen, then the taps again. Each direction answers whether it
was tuned, whether its test passed, the delays chosen and its two sweeps of 16
points, `o` passing and `#` failing; receive adds the tap chosen and its two
sweeps of the taps. A tuning that fails puts the chip's delays back and the
tap at 0.

It needs `init`, and control of the radio. A long request: its progress is
shown, and Ctrl-C cancels it.

## ARGUMENTS

- *WORDS*: the words tested a point, 1 to 4294967295; 100000 without it.

## EXAMPLES

```
$ zesdr --json tune
{"res":0,"cmd":"tune","words":100000,"rx":{"tuned":true,"ok":true,"clock_delay":0,"data_delay":1,"maps":["ooo#############","ooo#############"],"tap":8,"tap_maps":["####oooooooooooooo##############","#oooooooooooooo#################"]},"tx":{"tuned":true,"ok":true,"clock_delay":0,"data_delay":4,"maps":["##ooooo#########","################"],"tap":0,"tap_maps":[]}}
```

## SEE ALSO

- `init`
- `status`
