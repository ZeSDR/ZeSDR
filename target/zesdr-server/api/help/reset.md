# NAME

reset - the chip back to its power-up state

## SYNOPSIS

```
reset
```

## DESCRIPTION

Pulses the chip's reset line: the AD9361 is back in its power-up state and
loses its settings. Receive and transmit are switched off first, and a hold in
reset (`enable reset`) is released. The settings come back with `init`, which
every command that needs the chip set up waits for.

It needs control of the radio.

## ARGUMENTS

None.

## EXAMPLES

```
$ zesdr --json reset
{"res":0,"cmd":"reset"}
```

## SEE ALSO

- `init`
- `enable`
- `status`
