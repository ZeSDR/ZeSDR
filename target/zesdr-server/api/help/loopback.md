# NAME

loopback - the chip's digital loopback, on or off

## SYNOPSIS

```
loopback on|off
```

## DESCRIPTION

Switches the chip's digital loopback on or off: what is sent on the transmit
port comes back on the receive port, channel for channel, in place of the
receiver's samples. The `prbs` tests set the chip's test modes themselves and
end with all of them off, the loopback too.

It needs `init`, and control of the radio.

## ARGUMENTS

- *on*, *off*: the loopback's state.

## EXAMPLES

```
$ zesdr --json -i
loopback on
{"res":0,"cmd":"loopback","loopback":true}
loopback off
{"res":0,"cmd":"loopback","loopback":false}
```

## SEE ALSO

- `tone`
- `prbs`
