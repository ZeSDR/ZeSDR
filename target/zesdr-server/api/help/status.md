# NAME

status - the chip's state, the FPGA's temperature and supplies

## SYNOPSIS

```
status
```

## DESCRIPTION

Reads the chip's state: its state machine, the locks of its clock and its two
synthesizers, whether the transmit synthesizer is powered, and whether the
driver has been set up by `init` in this lease. Once it has, the reply adds the
transmit synthesizer's last time to lock, the chip's temperature, the data
port's mode and, in 1R1T, its two channels.

Beside the chip's state, every reply holds the FPGA's readings in `fpga`: its
die temperature and its six supply voltages, the PL's internal (`vccint_mv`),
the auxiliary (`vccaux_mv`), the block RAM's (`vccbram_mv`), the PS's internal
and auxiliary (`vccpint_mv`, `vccpaux_mv`) and the DDR memory's I/O
(`vccoddr_mv`). They are read whether or not anyone holds the radio; a board
whose Linux cannot read them answers without `fpga`.

A read: it needs no control of the radio, and changes nothing. While nobody
holds the radio the chip is held in reset: `initialized` is false, and what its
state and locks read means nothing. The chip measures its temperature once a
second: until its first measurement after `init`, up to 1.5 s, the reply has
no `temperature_mc`, and the reply of `init` itself never has it. Ask again a
moment later for the temperature.

## ARGUMENTS

None.

## EXAMPLES

While nobody holds the radio:

```
$ zesdr --json status
{"res":0,"cmd":"status","ensm":"other","ensm_state":15,"bbpll_locked":false,"rx_lo_locked":false,"tx_lo_locked":false,"tx_synth_on":true,"initialized":false,"fpga":{"temperature_mc":49462,"vccint_mv":997,"vccaux_mv":1799,"vccbram_mv":1000,"vccpint_mv":998,"vccpaux_mv":1803,"vccoddr_mv":1361}}
```

In a session, right after `init`, before the chip's first temperature:

```
$ zesdr --json -i
init
{"res":0,"cmd":"init","ensm":"fdd","ensm_state":10,"bbpll_locked":true,"rx_lo_locked":true,"tx_lo_locked":false,"tx_synth_on":false,"initialized":true,"tx_lock_us":2200,"mode":"2r2t"}
status
{"res":0,"cmd":"status","ensm":"fdd","ensm_state":10,"bbpll_locked":true,"rx_lo_locked":true,"tx_lo_locked":false,"tx_synth_on":false,"initialized":true,"tx_lock_us":2200,"mode":"2r2t","fpga":{"temperature_mc":49585,"vccint_mv":997,"vccaux_mv":1794,"vccbram_mv":999,"vccpint_mv":995,"vccpaux_mv":1795,"vccoddr_mv":1344}}
```

## SEE ALSO

- `init`
- `info`
- `enable`
