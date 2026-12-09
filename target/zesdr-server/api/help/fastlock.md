# NAME

fastlock - the receive LO tuned and stored as a fast-lock profile

## SYNOPSIS

```
fastlock SLOT FREQ
```

## DESCRIPTION

Tunes the receive LO to FREQ and stores it as the chip's fast-lock profile
SLOT, which band SLOT of a scan of the spectrum engine uses. A scan of two
bands or more needs a profile stored in this lease for each of its bands. A
later `rx lo` leaves fast-lock mode.

It needs `init`, and control of the radio.

## ARGUMENTS

- *SLOT*: the profile, 0 to 7.
- *FREQ*: the LO in Hz, with a fraction and a suffix `k`, `M` or `G` allowed,
  70 MHz to 6 GHz (AD9363: 325 MHz to 3.8 GHz).

## EXAMPLES

```
$ zesdr --json -i
fastlock 0 2400M
{"res":0,"cmd":"fastlock","frequency_slot":0,"rx_lo_hz":2400000000}
fastlock 1 2445M
{"res":0,"cmd":"fastlock","frequency_slot":1,"rx_lo_hz":2445000000}
```

## SEE ALSO

- `spectrum`
- `rx`
