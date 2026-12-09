# NAME

enable - which directions are on, read or switched

## SYNOPSIS

```
enable
enable rx|tx|both|off|reset
```

## DESCRIPTION

Without a word, reads which directions are on. With one, switches them and
answers what is on then: `rx` or `tx` switches the one named on and the other
off, `both` both on, `off` both off. `reset` switches both off and holds the
chip in reset: it loses its settings until `reset` or `init`; every other word
releases the hold and leaves the chip without its settings, so `init` follows.

Switching transmit on powers the transmit synthesizer up and waits for its
lock; without a lock the command fails with -37 and transmit stays off.
Switching it off powers the synthesizer down again. Switching receive off stops
a running scan of the spectrum engine. A read needs no control; a switch needs
it.

## ARGUMENTS

- *rx*, *tx*, *both*, *off*, *reset*: the directions, as above.

The reply's `enable` has a bit each: 1 receive, 2 transmit, 4 the chip held in
reset.

## EXAMPLES

```
$ zesdr --json -i
enable rx
{"res":0,"cmd":"enable","enable":1}
enable
{"res":0,"cmd":"enable","enable":1}
```

## SEE ALSO

- `rx`
- `tx`
- `init`
- `reset`
