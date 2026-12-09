# NAME

net - the shared network path: its limits, its bursts and its counts

## SYNOPSIS

```
net
net mtu rx|linux|sdr BYTES
net burst SDR LINUX
```

## DESCRIPTION

`net` reads the gateware's shared network path: the board's address (0.0.0.0
until a slot is bound for a computer), the three limits of a packet's size, the
wire's two bursts, and the counts of packets lost and where, the whole path's
and each slot's. The counts run from the gateware's reset and wrap at 2^32:
read them twice, some seconds apart, and a count that grew is a loss there. A
slot's bytes the server carries on past 2^32 only as far as it reads them at
least once in each 2^32 bytes: at the wire's full rate, read `net`, or
subscribe to it, at least about every 30 s. A restart of the server starts
them again from the gateware's 32-bit count. A read needs no control.

`net mtu` sets one limit, the largest IP packet: `rx` that the board receives
at all, from the wire; `linux` to and from Linux; `sdr` that a slot sends or
takes. A limit applies to every frame that starts after it is written; the
computer's interface and every switch between must pass as much, and for
`linux` Linux's own interface too.

`net burst` shares the wire when both send: SDR frames of the slots in a row
while Linux waits (0: the slots send only while Linux offers nothing), then
LINUX frames of Linux while the slots wait (0 counts as 1). Both take effect
together. Both forms answer as `net` and need control of the radio; their
settings are the board's and outlast the lease.

## ARGUMENTS

- *BYTES*: the largest IP packet, 576 to 9000; 1500 after the gateware's
  reset. The server checks the range.
- *SDR*, *LINUX*: frames in a row, 0 to 255; 0 and 1 after the gateware's
  reset. The server checks the range.

## EXAMPLES

```
$ zesdr --json -i
net mtu sdr 9000
{"res":0,"cmd":"net","ip":"198.51.100.10","rx_mtu":1500,"linux_mtu":1500,"sdr_mtu":9000,"sdr_burst":0,"linux_burst":1,"rx_errors":0,"rx_filtered":0,"rx_local_dropped":0,"rx_oversize":0,"linux_rx_dropped":0,"linux_tx_dropped":0,"linux_tx_local_dropped":0,"local_to_slots":0,"slots":[]}
net burst 8 1
{"res":0,"cmd":"net","ip":"198.51.100.10","rx_mtu":1500,"linux_mtu":1500,"sdr_mtu":9000,"sdr_burst":8,"linux_burst":1,"rx_errors":0,"rx_filtered":0,"rx_local_dropped":0,"rx_oversize":0,"linux_rx_dropped":0,"linux_tx_dropped":0,"linux_tx_local_dropped":0,"local_to_slots":0,"slots":[]}
```

The reply's `slots` holds each slot's counts, left out here.

## SEE ALSO

- `slot`
