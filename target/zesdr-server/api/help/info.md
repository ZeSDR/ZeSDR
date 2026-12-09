# NAME

info - the chip's identity, and what the board's gateware has

## SYNOPSIS

```
info
```

## DESCRIPTION

Reads the chip's identity from its product register (0x037): the device, its
product ID and its revision; names the features the board's gateware is
built with, of `iq_stream`, `spectrum_engine`, `downmixers` and `net_test`;
and gives the fastest DATA_CLK the gateware is built for, and the fastest
sample rate in 1R1T and in 2R2T. A command of a feature the board leaves out
is refused (-38), its error naming the feature; a rate above the fastest is
refused (-22).

It changes nothing, but reads the chip, which is on only while the radio's
lease is held: it takes the lease, and waits for it while another holds it.

## ARGUMENTS

None.

## EXAMPLES

```
$ zesdr --json info
{"res":0,"cmd":"info","device":"AD9361","product_id":"0x08","revision":2,"features":["iq_stream","spectrum_engine","downmixers","net_test"],"data_clk_max_hz":250000000,"rate_max_1r1t_hz":61440000,"rate_max_2r2t_hz":61440000}
```

## SEE ALSO

- `status`
- `rx`
