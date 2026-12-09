# NAME

init - the chip set up in full, in 2R2T or in 1R1T

## SYNOPSIS

```
init
init 1r1t RX TX
```

## DESCRIPTION

Sets the chip up in full with the board's settings: a reset, the clocks, the
synthesizers, the calibrations, manual receive gain. `init` alone sets up
2R2T, both channels each way, up to 61.44 MSPS. `init 1r1t RX TX` sets up
1R1T, one channel each way, receive channel RX and transmit channel TX in any
pairing, up to 61.44 MSPS, and sets the gateware's data port the same way:
the IQ stream then carries that one channel each way. Receive and transmit
stay off.

It answers as `status` does, without the chip's temperature, which the chip
has not measured yet: a `status` after it has it. A long request: its
progress is shown, and Ctrl-C cancels it, the chip left in reset. Run `tune`
after it, as every set-up needs. It needs control of the radio; taking
control powers the radio up in 2R2T already.

## ARGUMENTS

- *RX*: the receive channel of 1R1T, 1 or 2.
- *TX*: the transmit channel of 1R1T, 1 or 2.

## EXAMPLES

```
$ zesdr --json init 1r1t 1 1
{"res":0,"cmd":"init","ensm":"fdd","ensm_state":10,"bbpll_locked":true,"rx_lo_locked":true,"tx_lo_locked":false,"tx_synth_on":false,"initialized":true,"tx_lock_us":2200,"mode":"1r1t","rx_channel":1,"tx_channel":1}
```

## SEE ALSO

- `tune`
- `status`
- `reset`
- `rx`
