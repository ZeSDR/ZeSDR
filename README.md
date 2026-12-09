<p align="center">
  <a href="docs/images/branding/zesdr-logo.svg"><img alt="ZeSDR: Zero Ethernet Samples Dropped, Really." src="docs/images/branding/zesdr-logo.svg" height="110"></a>
  &nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;&nbsp;
  <a href="docs/images/branding/litex-sdr-logo.svg"><img alt="LiteX SDR" src="docs/images/branding/litex-sdr-logo.svg" height="110"></a>
</p>

# ZeSDR: The SDR That Lives on Your Network at Wire Speed

Upgrade the SDR you already own. [ZeSDR](https://zesdr.org) replaces the firmware of OpenSourceSDRLab's PlutoSky R2
and the MicroPhase AntSDR E200, Zynq-7020 boards with an AD9361 radio frontend, with a stack
written from the ground up: the FPGA gateware, the boot loader, the Linux and the radio server.
The gateware is based on [Migen](https://github.com/m-labs/migen) and [LiteX](https://github.com/enjoy-digital/litex) and written
fully in Python, without a line of hand-written Verilog or VHDL, and compiles cleanly into
hardware. Try it quickly from a microSD card, with no permanent change to your board: the same
firmware image boots from the card and from the internal QSPI flash, so you install it for good
only once you are convinced.

Both radios wire their Ethernet port to the FPGA, not to the processor, and ZeSDR makes the most
of it. The FPGA does the front-end DSP and the network's heavy lifting: checksums, segmentation,
interrupt coalescing and the sample streams themselves. Linux is offloaded and keeps its two
Cortex-A9 cores for your own work, while samples, spectra and narrow bands reach the network at
the gigabit link's full rate.

The FPGA gateware is [ZeSDR-gateware](https://github.com/ZeSDR/ZeSDR-gateware), the boot loader
[zynq-boot](https://github.com/ZeSDR/zynq-boot).

<p align="center">
  <a href="docs/images/architecture/network-fabric.png?raw=true"><img alt="The network fabric in the gateware: the Ethernet MAC, the shared path, Linux's MAC and DMA and the UDP slots, between the Ethernet PHY on the PL, Linux on the PS and the AD9361" src="docs/images/architecture/network-fabric.png" width="100%"></a>
</p>

More, the gateware's releases and support: [zesdr.org](https://zesdr.org). What each board
draws from its 5 V supply, from the switch-on through a GNSS take:
[the power measurements](docs/power-measurements.md).

This repository holds the board's software and the tools on the computer:

| Path | What |
|---|---|
| [target&#8288;/&#8288;zesdr&#8209;linux](target/zesdr-linux) | The board's Linux: Buildroot's external tree, the device trees, the root's scripts, `zesdr-launch`, `fw_update`, `zesdr-boot`, `zesdr-make-permanent`, `zesdr-backup` and `zesdr-make-store` |
| [target&#8288;/&#8288;zesdr&#8209;image](target/zesdr-image) | The boot image, for the flash and, as `BOOT.BIN`, a microSD card: the loader, the bitstream, the kernel, the device tree and the root |
| [target&#8288;/&#8288;zesdr&#8209;server](target/zesdr-server) | `zesdr-server`, the radio's one server on the board, in Go, with Analog Devices' no-OS driver |
| [target&#8288;/&#8288;zynq&#8209;boot](https://github.com/ZeSDR/zynq-boot) | The loader, zynq-boot: a repository of its own, a submodule here |
| [host](host) | The Python client `zesdr_client`, the command line `zesdr`, the waterfall and the serial console |
| [tools&#8288;/&#8288;zesdr&#8209;play](tools/zesdr-play) | `zesdr-play`, which records and plays the radio's streams at the link's full rate |
| [tools&#8288;/&#8288;gnss&#8209;sdr](tools/gnss-sdr) | gnss-sdr, built to decode the downmixers' GNSS recordings |
| [examples](examples) | Small programs on the Python client, written to be read: [loopdelay](examples/loopdelay) measures TX1 to RX1's delay at three carriers, and its spread as the distance light travels in it |

It builds against the gateware's releases at [zesdr.org](https://zesdr.org/bitstreams.html).

## Building

On Ubuntu. What runs on the board, and its image, is built in
[ZeSDR-builder](https://github.com/ZeSDR/ZeSDR-builder)'s container image, which holds the
board's toolchains and Go: the board's targets run in it with podman. The computer's tools
(`make venv`, `zesdr-play`, `gnss-sdr`) are built on the computer.

```sh
# 1. The sources: a shallow clone with its submodules
git clone --depth 1 --recurse-submodules --shallow-submodules https://github.com/ZeSDR/ZeSDR.git
cd ZeSDR

# 2. Once: podman and the computer's tools' packages, with sudo apt
make depend

# 3. Once: the builder image, pulled
make builder

# 4. The gateware releases at zesdr.org, shown as a table
make gateware-download

# 5. Release 0.1 of every board, into cache/gateware, each tarball checked against its SHA-256;
#    the builds below take it from there
make gateware-download VERSION=0.1
export ZESDR_RELEASE_PATH=$PWD/cache/gateware VERSION=0.1

# 6. The Python environment, its tools on PATH
make venv
source .venv/bin/activate

# 7. Every download of the board's build; what follows builds offline
make sources

# 8. The AntSDR E200's image, build/antsdr_e200/boot.bin, for the flash, and beside it its
#    microSD card's zip, zesdr-sdcard-antsdr_e200-0.1.zip: BOOT.BIN, AUTOEXEC.BAT and the
#    radio server
make sdcard BOARD=antsdr_e200

# 9. The PlutoSky R2's, sharing Linux's build
make sdcard BOARD=plutosky_r2

# 10. Both boards' images and microSD cards
ls -l build/*/boot.bin build/*/zesdr-sdcard-*.zip

# 11. The recorder, zesdr-play, built on the computer into the environment
make zesdr-play
```

Every target that takes the gateware needs its release named, `ZESDR_RELEASE_PATH` and
`VERSION`, and checks each tarball against its line in `SHA256SUMS`; only
`make gateware-download` downloads one (`BOARD=<board>` for one board's,
`ZESDR_RELEASE_PATH` for another directory). There is no default version and no default board.
`make venv` links the tools into the environment (`zesdr`, `waterfall.py`, `console.py`,
`gateware_release.py`, `bootgen.py`) and starts each once. `WITHOUT="NAME ..."` names a release
built without features. `make clean` deletes `build/`; `make clean_all` deletes the downloads
and `.venv` as well.

## From a microSD card, then for good

A board comes with its vendor's firmware. Booting ZeSDR from a microSD card leaves the board's
flash as it is: nothing is erased until you run `zesdr-make-permanent`. That one command first
backs the whole flash up onto the card and checks the copy, then writes ZeSDR into the flash and
makes its store there. Until then the board has no SSH (SSH takes public keys only, and a new
board holds none), so the first steps go over its USB serial console, which `console.py` drives:

```sh
# 1. The card's zip unpacked onto a FAT32 microSD card (SDHC, 32 GB at most), mounted at <card>
unzip build/antsdr_e200/zesdr-sdcard-antsdr_e200-0.1.zip -d <card> && sync

# 2. The card into the board, the boot switch to SD, the power off and on:
#    AntSDR E200 "BOOT QSPI SD" to SD; PlutoSky R2 both switches up

# 3. Once: you in the group of the console's port; log in again after it
sudo usermod -aG dialout "$USER"

# 4. For good, over the serial console (here /dev/ttyACM0): the flash backed up onto the card
#    and checked, then ZeSDR written into it and its store made
console.py --port /dev/ttyACM0 run 'sudo zesdr-make-permanent'

# 5. Once, where ~/.ssh/id_ed25519.pub is missing: your SSH key pair
ssh-keygen -t ed25519

# 6. Your SSH public key onto the board, at once, without a reboot
console.py --port /dev/ttyACM0 provision --key ~/.ssh/id_ed25519.pub

# 7. The boards on your network, by the names they broadcast over mDNS: each board's
#    zesdr-XXXX and its address
avahi-browse -rtp _ssh._tcp | grep '^=.*zesdr'

# 8. A login
ssh zesdr@zesdr-XXXX.local

# 9. At the next power cycle the boot switch to QSPI: the board boots ZeSDR from its flash
#    AntSDR E200 "BOOT QSPI SD" to QSPI; PlutoSky R2 switch 1 up, switch 2 down
```

`zesdr-XXXX.local`
is the board's name, from its MAC address, which `zesdr-make-permanent` keeps; the serial console
also shows it as the boot ends (`network: zesdr-XXXX.local, ...`), for a network where mDNS does
not reach. `avahi-browse` is Ubuntu's `avahi-utils`.

The backup is on the card, `backup/zesdr-XXXX-boot.bin` and `backup/zesdr-XXXX-persistent.bin`,
the flash's two partitions as they were, written onto the card and read back from it before
anything is erased; keep a copy of them off the card. Without step 4 the board stays as it was:
with the switch back to QSPI, it boots its old firmware. To go back to it after step 4,
`fw_update -R` writes each partition back from the card and reads it back:

```sh
# On the board, over SSH or the serial console.

# 1. Stop the card's script and its containers, the radio server among them, so that nothing
#    holds the store; the card stays mounted, with the backup on it
sudo zesdr-launch autoexec stop
sudo zesdr-launch stop --all

# 2. Write the boot partition back from its backup; it is read back and compared
sudo fw_update -R -d boot /media/sd/backup/zesdr-XXXX-boot.bin

# 3. Write the store's partition back the same way, the store unmounted first
sudo fw_update -R -d persistent -m /persistent /media/sd/backup/zesdr-XXXX-persistent.bin

# 4. Restart: with the boot switch at QSPI the board boots its old firmware
sudo reboot
```

A board that runs ZeSDR takes later builds over the network:

```sh
# The radio server, put on the board's card
make zesdr-server-install TO=zesdr-XXXX.local

# The image, written to the board's flash
make flash BOARD=antsdr_e200 TO=zesdr-XXXX.local
```

## Licence

Apache License 2.0, see [LICENSE](LICENSE). Third-party code keeps its own terms; it is listed
in [the third-party register](3rdparty.md).

This project was developed with the help of an AI coding agent.
