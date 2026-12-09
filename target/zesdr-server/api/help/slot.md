# NAME

slot - the gateware's UDP slots: read, bound to Linux or to a computer, off

## SYNOPSIS

```
slot
slot N linux PORT
slot N ethernet PORT REMOTE REMOTE_PORT REMOTE_MAC [board ADDRESS]
slot N ethernet PORT client REMOTE_PORT [board ADDRESS]
slot N off
```

## DESCRIPTION

`slot` reads the eight slots. `slot N linux PORT` binds slot N to Linux on the
board: its port and its remote's both PORT, its remote 192.0.2.1, so that a
program on the board talks to it at 192.0.2.2 without its frames reaching the
wire.

`slot N ethernet PORT REMOTE REMOTE_PORT REMOTE_MAC` sends slot N's stream to a
computer on the network: from the board's port PORT to REMOTE's port
REMOTE_PORT and its MAC address REMOTE_MAC. With `client` in place of REMOTE,
`slot N ethernet PORT client REMOTE_PORT` sends it to the computer this
command runs on: the server takes its address as the connection sees it, and
its MAC address from the board's neighbour table; it is refused on the board's
own Unix socket and from an address that is no unicast one. The board's own address is Linux's on `eth0`, its DHCP
lease, unless `board ADDRESS` gives it; without either the command is refused
(-99). The board's address is written first, then the slot's settings, which
take effect together.

`slot N off` switches slot N off: its port 0, its remote's address, port and
MAC address cleared, in one step. A slot keeps its settings until it is set
again or switched off, or the lease ends. A read needs no control; the others
need it.

## ARGUMENTS

- *N*: the slot, 0 to 7: 0 the Test Stream's, 1 the IQ stream's, 2 the
  downmixers', 3 the spectrum engine's.
- *PORT*, *REMOTE_PORT*: UDP ports, 1 to 65535.
- *REMOTE*, *ADDRESS*: IPv4 addresses, dotted (`198.51.100.20`).
- *REMOTE_MAC*: the computer's MAC address, its interface's
  (`ip link show`), six bytes in hex apart by colons (`02:00:00:00:00:01`).

## EXAMPLES

A slot keeps its binding only while the lease does, so it is bound in the
session that uses it:

```
$ zesdr --json -i
slot 2 ethernet 5002 198.51.100.20 45004 02:00:00:00:00:01
{"res":0,"cmd":"slot","slot":2,"bound":"ethernet","port":5002,"remote":"198.51.100.20","remote_port":45004,"remote_mac":"02:00:00:00:00:01","board":"198.51.100.10"}
slot 3 ethernet 5003 client 45003
{"res":0,"cmd":"slot","slot":3,"bound":"ethernet","port":5003,"remote":"198.51.100.20","remote_port":45003,"remote_mac":"02:00:00:00:00:01","board":"198.51.100.10"}
slot 3 off
{"res":0,"cmd":"slot","slot":3,"bound":"off","port":0,"remote":"0.0.0.0","remote_port":0,"remote_mac":"00:00:00:00:00:00"}
```

## SEE ALSO

- `spectrum`
