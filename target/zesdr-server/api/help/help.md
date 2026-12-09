# NAME

help - the commands, or the page of one

## SYNOPSIS

```
help [COMMAND]
```

## DESCRIPTION

Without a command, lists the commands, each with what it does. With one,
shows its page: what it does, its forms, its arguments, examples, and the
commands it works with. `zesdr COMMAND --help` shows the same page. It needs
no board.

On a terminal a page is shown man-page style, in colour, through the pager
(`$PAGER`, else `less -R`) when it is longer than the screen; with `--plain`
it is plain text without a pager. Off a terminal, or with `--json`, `help`
answers one JSON line, as every command does: the commands, each with its
name and what it does, or the command and its page's sections, each section
its text as the page writes it.

## ARGUMENTS

- *COMMAND*: a command's name; `exit` shows the page of `quit`. Without it,
  the list.

## EXAMPLES

```
$ zesdr --json help
{"res":0,"cmd":"help","commands":[{"name":"downmix","what":"the four downmixers: a band each, moved to 0 Hz and decimated"},{"name":"enable","what":"which directions are on, read or switched"},{"name":"ensm","what":"the chip's state machine forced to ALERT or FDD"},{"name":"eye","what":"the gateware's receive delay swept over its 32 taps"},{"name":"fastlock","what":"the receive LO tuned and stored as a fast-lock profile"},{"name":"help","what":"the commands, or the page of one"},{"name":"info","what":"the chip's identity"},{"name":"init","what":"the chip set up in full, in 2R2T or in 1R1T"},{"name":"key","what":"a public key's fingerprint, the name the board grants it by"},{"name":"loopback","what":"the chip's digital loopback, on or off"},{"name":"net","what":"the shared network path: its limits, its bursts and its counts"},{"name":"port","what":"the data port's state and its next 16 received samples"},{"name":"prbs","what":"the data port's tests with a pseudo-random pattern"},{"name":"quit","what":"ends a session, as exit does"},{"name":"reg","what":"the chip's registers, read or written"},{"name":"reset","what":"the chip back to its power-up state"},{"name":"rx","what":"the receiver's LO, sample rate, RF bandwidth and gain"},{"name":"slot","what":"the gateware's UDP slots: read, bound to Linux or to a computer, off"},{"name":"spectrum","what":"the spectrum engine's scan: started, stopped, read"},{"name":"status","what":"the chip's state"},{"name":"stream","what":"the IQ stream: its state, receive, transmit, idle and full duplex"},{"name":"time","what":"the board's clock and its synchronisation with its time servers"},{"name":"tone","what":"the chip's test tone into its transmit or its receive path"},{"name":"tune","what":"the data port's delays tuned to the centre of their eye"},{"name":"tx","what":"the transmitter's LO, sample rate, RF bandwidth and gain"},{"name":"wav","what":"WAV files sent and received over the IQ stream"}]}
```

## SEE ALSO

- `quit`
