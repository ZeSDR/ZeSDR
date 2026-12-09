# NAME

prbs - the data port's tests with a pseudo-random pattern

## SYNOPSIS

```
prbs rx|loopback [WORDS]
prbs tx
prbs status
prbs stop
```

## DESCRIPTION

`prbs rx` tests the receive direction: the chip sends its test pattern and the
gateware checks it. `prbs loopback` tests both directions: the gateware sends
its pattern and the chip returns it on the receive port. With WORDS the test
checks that many words, with receive and transmit switched on for the run and
`enable` left as it was, and answers with the words, the errors and whether it
finished; a long request, with its progress, which Ctrl-C cancels. Without
WORDS, or with 0, the test starts open-ended, with `enable` as it is, and runs
until `prbs stop`.

`prbs status` reads the running test's words, errors and whether it is done;
it needs no control. The words and the errors are 32-bit counts of the
gateware, which the server carries on past 2^32 as long as it reads them at
least once in each 2^32 words: an open-ended test is read by `prbs status`, or
by a subscription to it, at least that often. `prbs stop` stops the test and
switches the chip's test modes off. `prbs tx` puts the chip's test pattern
into its transmit path, towards the antenna, where nothing checks it, until
`prbs stop`.

Each needs `init`; all but `prbs status` need control of the radio.

## ARGUMENTS

- *WORDS*: the words to check, 1 to 4294967295; 0 or none starts the test
  open-ended.

## EXAMPLES

```
$ zesdr --json -i
prbs rx 1000000
{"res":0,"cmd":"prbs","mode":"rx","words":1000000,"errors":0,"done":true}
prbs loopback
{"res":0,"cmd":"prbs","mode":"loopback","running":true}
prbs status
{"res":0,"cmd":"prbs","words":52428800,"errors":0,"done":false}
prbs stop
{"res":0,"cmd":"prbs","words":61440000,"errors":0,"done":true}
```

## SEE ALSO

- `tune`
- `eye`
- `port`
