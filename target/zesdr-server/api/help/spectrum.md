# NAME

spectrum - the spectrum engine's scan: started, stopped, read

## SYNOPSIS

```
spectrum
spectrum BANDS DWELL DELAY [scan_wait SCAN_WAIT] [blocks START SIZE COUNT WIDTH [log2 | linear SHIFT]]
spectrum off
```

## DESCRIPTION

The spectrum engine sends the spectrum of the receive channel, an FFT made in
the gateware, as UDP datagrams on slot 3. `spectrum BANDS DWELL DELAY` starts
its scan and switches the chip's receive on. With one band it watches the
receive LO as it is, its tracking loops on. With 2 to 8 it hops: band b on the
fast-lock profile b that `fastlock` stored in this lease, the tracking loops
off. Each band dwells DWELL samples, the first DELAY of them left out while the
LO settles, then SCAN_WAIT samples follow each series. A frame's bins go out
as COUNT datagrams of SIZE bins from bin START on, each bin WIDTH bits, on the
log2 scale or the linear one shifted right by SHIFT. Without `blocks`, the
whole spectrum in 16 bits, in the fewest datagrams that fit a payload of slot
3.

It needs `init 1r1t RX TX`, slot 3 bound, and control of the radio. Refused: a
dwell that holds no frame after the delay, blocks past the last bin or larger
than a payload of slot 3, a band whose profile is not stored. The scan stops
with `spectrum off`, and with whatever ends what its bands are: `rx lo`,
`rx rate` or `tx rate`, receive switched off, `reset` and `init`.

`spectrum` reads the engine's registers and counts: the FFT's size, the scan's
settings, the spectra sent whole and those lost by each way, and the band now
scanned. A read needs no control.

## ARGUMENTS

- *BANDS*: the bands, 1 to 8.
- *DWELL*: samples a band, 1 to 4294967295.
- *DELAY*: samples left out at a band's start, 0 to 4294967295; 0 for one band.
- *SCAN_WAIT*: samples after each series, 0 to 4294967295; 0 without it.
- *START*: the first bin, 0 to the FFT's points - 1.
- *SIZE*: bins a datagram, within a payload of slot 3.
- *COUNT*: datagrams a frame, 1 to 255, not past the last bin.
- *WIDTH*: bits a bin, 8 or 16.
- *SHIFT*: the linear scale's right shift, 0 to 63.

## EXAMPLES

One band at 2.4 GHz, a spectrum every 8192 samples, slot 3 sending to the
computer the session runs on, in one session, as the scan needs:

```
$ zesdr --json -i
init 1r1t 1 1
{"res":0,"cmd":"init","ensm":"alert","ensm_state":5,"bbpll_locked":true,"rx_lo_locked":true,"tx_lo_locked":false,"tx_synth_on":false,"initialized":true,"tx_lock_us":0,"mode":"1r1t","rx_channel":1,"tx_channel":1}
rx lo 2.4G
{"res":0,"cmd":"rx","setting":"lo","lo_hz":2400000000,"gain_mdb":[]}
slot 3 ethernet 5003 client 45003
{"res":0,"cmd":"slot","slot":3,"bound":"ethernet","port":5003,"remote":"198.51.100.20","remote_port":45003,"remote_mac":"02:00:00:00:00:01","board":"198.51.100.10"}
spectrum 1 8192 0 scan_wait 122880
{"res":0,"cmd":"spectrum","fft_size":13,"points":8192,"running":true,"bands":1,"dwell":8192,"delay":0,"scan_wait":122880,"block_start":0,"block_size":512,"block_count":16,"width":16,"scale":"log2","shift":0,"frames":0,"skipped":0,"unsent":0,"lost":0,"band":0}
spectrum off
{"res":0,"cmd":"spectrum","fft_size":13,"points":8192,"running":false,"bands":0,"dwell":8192,"delay":0,"scan_wait":122880,"block_start":0,"block_size":512,"block_count":16,"width":16,"scale":"log2","shift":0,"frames":7481,"skipped":0,"unsent":0,"lost":0,"band":0}
```

The reply of `init` is an earlier server's with its temperature left out,
not yet read from this server.

## SEE ALSO

- `fastlock`
- `slot`
- `rx`
- `init`
