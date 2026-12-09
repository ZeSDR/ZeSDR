# NAME

quit - ends a session, as exit does

## SYNOPSIS

```
quit
exit
```

## DESCRIPTION

Ends a session of `zesdr -i` or `zesdr -s FILE`: the rest of the input or the
script is not run. The session gives the radio's lease back, which powers the
radio down: nothing the session set carries to the next holder. The end of
the input, Ctrl-D on a terminal, ends a session as well. As one command,
`zesdr quit` does nothing.

## ARGUMENTS

None.

## EXAMPLES

```
$ zesdr --json -i
time
{"res":0,"cmd":"time","synchronised":true,"server":"192.168.1.1","offset_us":-1250,"last_sync":1796290200,"stratum":2}
quit
```

## SEE ALSO

- `help`
