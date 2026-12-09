# NAME

time - the board's clock and its synchronisation with its time servers

## SYNOPSIS

```
time
```

## DESCRIPTION

Reads the server's clock: whether it is synchronised, the time server it
asked last, the system clock's offset from that server at its last reply,
when that reply came, in seconds since 1970 (UTC), and the server's stratum.
The board asks its time servers on its own schedule; no command makes it ask
sooner.

A read: it needs no control of the radio, and changes nothing. A login by a
token is taken only while the clock is synchronised.

## ARGUMENTS

None.

## EXAMPLES

```
$ zesdr --json time
{"res":0,"cmd":"time","synchronised":true,"server":"192.168.1.1","offset_us":-1250,"last_sync":1796290200,"stratum":2}
```

## SEE ALSO

- `help`
