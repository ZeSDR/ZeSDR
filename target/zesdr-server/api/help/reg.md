# NAME

reg - the chip's registers, read or written

## SYNOPSIS

```
reg read ADDRESS [COUNT]
reg write ADDRESS VALUE
```

## DESCRIPTION

`reg read` reads COUNT of the AD9361's registers from ADDRESS upwards, one
without COUNT; it needs no control, but the radio must be on, held by someone.
`reg write` writes one register; it needs control of the radio. The driver
does not know of a write: a register it keeps may be set again by the next
command that touches it.

## ARGUMENTS

- *ADDRESS*: the register, 0 to 0x3FF, decimal or hexadecimal with `0x`.
- *COUNT*: the registers to read, 1 to 256, not past 0x3FF; 1 without it.
- *VALUE*: the value to write, 0 to 0xFF.

## EXAMPLES

```
$ zesdr --json -i
reg read 0x37
{"res":0,"cmd":"reg","address":"0x037","values":["0x0a"]}
reg write 0x3f4 0x0b
{"res":0,"cmd":"reg","address":"0x3f4","values":[],"value":"0x0b"}
```

## SEE ALSO

- `info`
- `status`
