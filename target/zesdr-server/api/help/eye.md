# NAME

eye - the gateware's receive delay swept over its 32 taps

## SYNOPSIS

```
eye [WORDS]
```

## DESCRIPTION

Sweeps the gateware's receive delay over its 32 taps with the chip's test
pattern, checking WORDS words at each tap, and puts the tap back as it was.
The reply gives the words per tap, one tap's delay in femtoseconds, and the
words that differed at each tap: the taps without errors are the receive
eye.

Receive and transmit are switched on for the run and `enable` is left as it
was. It runs at the sample rate as it is; a tap that gets no data clock counts
every word as an error. It needs `init`, and control of the radio. A long
request: its progress is shown, and Ctrl-C cancels it.

## ARGUMENTS

- *WORDS*: the words checked a tap, 1 to 4294967295; 1000000 without it.

## EXAMPLES

```
$ zesdr --json eye 100000
{"res":0,"cmd":"eye","words":100000,"tap_fs":78125,"errors":[100000,100000,100000,100000,61234,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,0,312,100000,100000,100000]}
```

## SEE ALSO

- `tune`
- `port`
- `prbs`
