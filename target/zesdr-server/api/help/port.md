# NAME

port - the data port's state and its next 16 received samples

## SYNOPSIS

```
port
```

## DESCRIPTION

Reads the data port, the chip's sample interface to the gateware: its clock as
counted over the last whole second, which gives a new rate within two seconds
of its setting by `rx rate`, `init` or `tune`; the transmit port's source (0
zeros, 1 the gateware's pattern, 2 the stream), whether the transmit amplifier
is on while the chip transmits, which directions are on (as `enable` gives
them), the gateware's receive delay tap and one tap's delay in femtoseconds,
the frame errors of the last test, the times the port's turn slipped against
the chip's frame while a direction was on since the radio's last power-up, that
of the grant of control, its tuning left out (`turn_slips`, each a sample in no
instant), and the next 16 samples the port received. Each sample is its channel
(0 RX1, 1 RX2), I and Q as the chip sends them, 12-bit two's complement in hex,
and whether its frame bits disagree. Without a data clock there are no samples.

It writes the port's capture registers, so it needs control of the radio.

## ARGUMENTS

None.

## EXAMPLES

```
$ zesdr --json port
{"res":0,"cmd":"port","data_clk_hz":61440000,"tx_source":2,"tx_amp":0,"enable":1,"rx_delay":0,"tap_fs":78125,"frame_errors":0,"turn_slips":0,"samples":[{"channel":0,"i":"0x003","q":"0xff6","frame_error":false},{"channel":0,"i":"0xffd","q":"0x004","frame_error":false}]}
```

The reply holds 16 samples; two are shown here.

## SEE ALSO

- `tune`
- `eye`
- `prbs`
- `enable`
