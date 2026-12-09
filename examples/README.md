# Examples

Small, complete Python programs that drive a ZeSDR board's radio through its Python client,
`zesdr_client`. Each is one readable file with its own README, written to be learnt from: what it
measures, and how.

| Example | What it shows |
|---|---|
| [loopdelay](loopdelay) | How long a sample takes from TX1 to RX1, from 10 000 replies at each of 1.5, 3 and 6 GHz, measured in 100 groups: full duplex, cross-correlation, and how averaging many noisy replies narrows the delay's spread, shown as the distance light travels in it |

## Running an example

From a computer, in ZeSDR's Python environment (`make venv`, then `source .venv/bin/activate`), the
program reaches the board's radio server over the network, logged in with your SSH key as
`zesdr_client` does ([the radio from Python](../README.md)):

```sh
python3 examples/loopdelay/loopdelay.py --board zesdr-XXXX.local
```

On the board itself it runs in a container that has Python and NumPy beside the radio server, and
reaches the server on the board's own socket without a login:

```sh
python3 loopdelay.py
```

Every example takes the radio's lease while it runs: a program that holds the radio makes it wait
its turn.
