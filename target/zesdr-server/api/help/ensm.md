# NAME

ensm - the chip's state machine forced to ALERT or FDD

## SYNOPSIS

```
ensm alert|fdd
```

## DESCRIPTION

Forces the chip's state machine to ALERT or to FDD through its driver, as
`tune` does around a change of a data port delay (the chip's registers 0x006
and 0x007), and answers with the chip's state as `status` gives it.

It needs `init`, and control of the radio.

## ARGUMENTS

- *alert*, *fdd*: the state.

## EXAMPLES

```
$ zesdr --json ensm alert
{"res":0,"cmd":"ensm","ensm":"alert","ensm_state":5,"bbpll_locked":true,"rx_lo_locked":true,"tx_lo_locked":false,"tx_synth_on":false,"initialized":true,"tx_lock_us":0,"temperature_mc":41500,"mode":"2r2t"}
```

## SEE ALSO

- `status`
- `tune`
- `enable`
