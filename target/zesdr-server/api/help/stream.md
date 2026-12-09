# NAME

stream - the IQ stream: its state, receive, transmit, idle and full duplex

## SYNOPSIS

```
stream
stream rx CHANNELS [SETS]
stream tx on|off
stream idle MS
stream duplex on|off
```

## DESCRIPTION

The IQ stream carries samples between the chip and the network through its
slot, slot 1. `stream` reads its state: its settings, the 64-bit sample
counter, and the counts of its packets each way and of those lost. Every form
answers with the same fields, read after its change.

`stream rx CHANNELS [SETS]` receives the channels in CHANNELS, in packets of
SETS sample sets; the chip's receive is on while any channel is, switched on
before the stream starts, so that a run's first sample is the chip's.
`stream tx on` transmits what the stream delivers: the stream as the transmit
port's source, playing, the transmit amplifier and the chip's transmit, all
four on; `stream tx off` switches the four off. `stream idle MS` sends a packet of the
header alone after MS milliseconds without a packet. `stream duplex on`
returns, for every packet transmit plays, a receive packet of its counter and
sets, on the channels of `stream rx`.

A read needs no control; the others need control of the radio, and `init`.
The packet's format is the IQ stream's design.

## ARGUMENTS

- *CHANNELS*: a bit each, 0 to 3: 1 channel 1, 2 channel 2, 3 both; 0
  switches receive off.
- *SETS*: sample sets a packet, 1 to as many as a packet holds at the SDR's
  MTU (`net`): 485 of one channel, 242 of two at an MTU of 1500 bytes; as it
  is without it.
- *MS*: 0 to 2000; 0: never.

## EXAMPLES

```
$ zesdr --json -i
stream rx 1 485
{"res":0,"cmd":"stream","rx_channels":1,"rx_sets":485,"idle_ms":0,"tx_enable":0,"tx_free_kb":0,"tx_fault":0,"counter":3072,"rx_packets":0,"rx_held":0,"rx_dropped":0,"tx_packets":0,"tx_unknown":0,"tx_late":0,"tx_overflow":0,"tx_flushed":0,"tx_disabled":0,"tx_source":2,"enable":1,"duplex":0}
stream
{"res":0,"cmd":"stream","rx_channels":1,"rx_sets":485,"idle_ms":0,"tx_enable":0,"tx_free_kb":0,"tx_fault":0,"counter":61443072,"rx_packets":126686,"rx_held":0,"rx_dropped":0,"tx_packets":0,"tx_unknown":0,"tx_late":0,"tx_overflow":0,"tx_flushed":0,"tx_disabled":0,"tx_source":2,"enable":1,"duplex":0}
```

## SEE ALSO

- `slot`
- `wav`
- `enable`
