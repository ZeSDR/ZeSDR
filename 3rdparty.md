# Third-party software

The one register of the code in this repository that was not written for it, as a git submodule
or as a copy, and of the third-party software its builds fetch. Each keeps its own licence and
notices; the project's own code is under the Apache License 2.0 ([LICENSE](LICENSE)). The
loader's third-party code, and the packages it installs, are in
[zynq-boot's register](https://github.com/ZeSDR/zynq-boot/blob/main/3rdparty.md); the
gateware's in [ZeSDR-gateware's](https://github.com/ZeSDR/ZeSDR-gateware/blob/main/3rdparty.md).

## In the repository

| Path | What | Source and version | Licence | How it is used |
|---|---|---|---|---|
| `target/zynq-boot` | The project's loader | [ZeSDR/zynq-boot](https://github.com/ZeSDR/zynq-boot), a shallow git submodule pinned to commit `42b3c8dac21e011fa0eb19af0d3fba0a07d25720` (2026-12-10) | Apache-2.0 | The loader and `bootgen.py`, which makes the image for the flash and a card |
| `target/zesdr-server/3rdparty/no-OS` | Analog Devices' no-OS: its AD9361 driver, for `zesdr-server` | [analogdevicesinc/no-OS](https://github.com/analogdevicesinc/no-OS), a shallow git submodule pinned to `main`'s commit `1c6b3678acb7577171c9f2dc4f012388af2f534e` (2026-11-23); used without changes | BSD-3-Clause (each file's SPDX line; [LICENSE_BSD](https://github.com/analogdevicesinc/no-OS/blob/main/LICENSE_BSD)) | Compiled through cgo into `zesdr-server` ([target/zesdr-server/internal/radio/chip](target/zesdr-server/internal/radio/chip), its `noos_*.c` files, the include directories from its Makefile's `NO_OS`): the AD9361 driver (`drivers/rf-transceiver/ad9361`: `ad9361.c`, `ad9361_api.c`, `ad9361_util.c`, `ad9361_conv.c`, `ad9361_ext_band_ctrl.c`), the SPI and GPIO layers (`drivers/api`), `util/no_os_util.c`, `no_os_alloc.c`, `no_os_mutex.c`, the headers of `include/` and `axi_adc_core.h`; built with `AXI_ADC_NOT_PRESENT` (none of ADI's FPGA cores) |
| `tools/zesdr-play/3rdparty/tomlplusplus` | toml++, a TOML parser for C++17, header-only | [marzer/tomlplusplus](https://github.com/marzer/tomlplusplus), a shallow git submodule pinned to the tag `v3.4.0`'s commit `30172438cee64926dc41fdd9c11fb3ba5b2ba9de` (2023-10-13); used without changes | MIT ([LICENSE](https://github.com/marzer/tomlplusplus/blob/v3.4.0/LICENSE)) | Its single header `toml.hpp`, compiled into `zesdr-play`: the tool's settings file read |
| [target/zesdr-server/internal/radio/chip/parameters.go](target/zesdr-server/internal/radio/chip/parameters.go) | The AD9361's initial parameters, a translation into Go of no-OS's `default_init_param`, field by field | no-OS's `projects/ad9361/src/main.c` at the commit above, changed for the E200 where marked (MicroPhase's values) | BSD-3-Clause for the values, ADI's notice kept, beside the project's Apache-2.0 notice for the translation | `zesdr-server`'s settings for the driver's `init` |
| [host/waterfall.py](host/waterfall.py)'s `VIRIDIS_TABLE` | The colour map viridis, 248 colours of it | [Matplotlib](https://github.com/matplotlib/matplotlib)'s `_cm_listed.py`, sampled as Matplotlib 3.11.2 gives it | CC0-1.0 | The palette of the spectrum engine's waterfall |

## Buildroot

| Path | What | Source and version | Licence | How it is used |
|---|---|---|---|---|
| `build/buildroot-2026.02.3` (not in git) | [Buildroot](https://buildroot.org), the build system for the Linux kernel and the root filesystem, with ZeSDR-builder's image's toolchain as its external toolchain | The release tarball `buildroot-2026.02.3.tar.xz` (LTS) from [buildroot.org](https://buildroot.org/downloads/), pinned by its SHA-256 in [target/zesdr-linux/Makefile](target/zesdr-linux/Makefile), which fetches it with `curl`, checks and unpacks it; used without changes | GPL-2.0+ (Buildroot itself) | Run with the external tree `target/zesdr-linux/external` into `build/linux` |
| `cache/linux/wireguard-tools` (not in git) | [wireguard-tools](https://git.zx2c4.com/wireguard-tools/about/)' `wg` | 1.0.20250521, Buildroot's package, checked by its SHA-256; the tarball from upstream's [snapshot](https://git.zx2c4.com/wireguard-tools/snapshot/), or from Buildroot's mirror [sources.buildroot.net](https://sources.buildroot.net/) where that does not answer, the same SHA-256 | GPL-2.0 | `/usr/bin/wg` for the kernel's WireGuard |

Buildroot downloads the sources of what it builds (the Linux kernel, BusyBox, Dropbear, sudo,
mdnsd, gesftpserver, wireguard-tools, crun with yajl, libcap and argp-standalone (crun's container user and capabilities, and its command line's
parser, which musl lacks; yajl is also `zesdr-launch`'s JSON reader), and its host tools)
into `cache/linux/`, each checked against a hash: Buildroot's own `.hash` files pin every
package it knows, and the external tree's `patches/linux/linux.hash` pins the kernel, whose
version it does not know. Their list is Buildroot's, not repeated here. The kernel's code is
used as it is, without a patch. The C library (musl) and GCC's runtime libraries (libatomic) on
the board come from the builder image's toolchain, whose register is
[ZeSDR-builder's](https://github.com/ZeSDR/ZeSDR-builder/blob/main/3rdparty.md).

Much of that code is under the GPL, the Linux kernel and BusyBox among it. The image built from
it, once given to others (a board shipped with it in its flash or on a card, a firmware download), obliges
whoever distributes it to offer the complete corresponding source of those parts, with any
changes made to them, under their licences. `make linux` does not collect that material;
Buildroot's `legal-info` does, on request, in the builder image, into `build/linux/legal-info`
(`make legal-info`).

## gnss-sdr

| Path | What | Source and version | Licence | How it is used |
|---|---|---|---|---|
| `build/gnss-sdr` (not in git) | [gnss-sdr](https://gnss-sdr.org), the open-source GNSS receiver, to decode the downmixers' recordings | The release tarball of v0.0.22 from [GitHub](https://github.com/gnss-sdr/gnss-sdr/releases/tag/v0.0.22), pinned by its SHA-256 in [tools/gnss-sdr/Makefile](tools/gnss-sdr/Makefile), which fetches it with `curl`, checks it and builds it (`make gnss-sdr`) with every front end off; used without changes | GPL-3.0-or-later | Run on this computer: `gnss-sdr` and `volk_gnsssdr_profile` in `.venv/bin`, with the configuration [gnss-sdr.conf](tools/gnss-sdr/gnss-sdr.conf) |

**Verification only, and optional:** gnss-sdr checks the raw data the downmixers record, on the host. No production code uses it:
nothing of it is linked into, copied into or shipped with the gateware, `zesdr`, the board's
Linux or a flash image, and no default build target, image or offline test needs it. It is
built only on request, by `make gnss-sdr`.

It builds on Ubuntu's packages (GNU Radio with VOLK, Abseil, Armadillo with BLAS and LAPACK,
Boost, Matio, PugiXML, Protocol Buffers, OpenSSL, Mako), installed by `make gnss-sdr-deps`, and downloads nothing else:
the Makefile fails a configuration that announces a download and a build that runs one. Its
bundled volk_gnsssdr is part of its source.

## zesdr-server's Go modules

The radio server's third-party Go modules, pinned by the module
[target/zesdr-server](target/zesdr-server)'s `go.mod` (the version) and `go.sum` (each module's
hash, checked at every download: the committed `go.sum` is what is trusted), and not in git:
`make zesdr-server-modules` fetches them from Go's module mirror into the main checkout's
`cache/go-mod`, which git ignores, once for each content of `go.mod` and `go.sum`, and every
build reads them there alone, offline. The Go of
[ZeSDR-builder](https://github.com/ZeSDR/ZeSDR-builder)'s image builds them; the packages the
module uses are those named under *How it is used*.

| Module | What | Source and version | Licence | How it is used |
|---|---|---|---|---|
| `google.golang.org/protobuf` | Go's Protocol Buffers | [protocolbuffers/protobuf-go](https://github.com/protocolbuffers/protobuf-go), v1.36.12, pinned by `go.mod` and `go.sum` | BSD-3-Clause | `protoc-gen-go` (the module's tool), built to generate the package `api` from `zesdr.proto`; the generated code's runtime, the JSON subprotocol (`protojson`), the descriptors (`protodesc`) |
| `github.com/coder/websocket` | A WebSocket library | [coder/websocket](https://github.com/coder/websocket), v1.8.15, pinned by `go.mod` and `go.sum` | ISC | The WebSocket of the server's API |
| `github.com/beevik/ntp` | An SNTP client | [beevik/ntp](https://github.com/beevik/ntp), v1.6.0, pinned by `go.mod` and `go.sum` | BSD-2-Clause | The board's clock (`ARCH-112`) |
| `golang.org/x/net` | Go's supplementary networking | [golang/net](https://go.googlesource.com/net), v0.62.0, pinned by `go.mod` and `go.sum` | BSD-3-Clause | `ipv4`, through the SNTP client |
| `golang.org/x/sys` | Go's system calls | [golang/sys](https://go.googlesource.com/sys), v0.50.0, pinned by `go.mod` and `go.sum` | BSD-3-Clause | `unix`: the radio's devices (mmap, flock, the SPI's and the GPIO's ioctls); `windows`, through the SNTP client and `x/net`, built for Windows alone |

## Python packages

Installed by `make venv` from [requirements.txt](requirements.txt), each pinned; zynq-boot's list is
included from its submodule.

| Package | Source and version | Licence | How it is used |
|---|---|---|---|
| NumPy | PyPI, 2.5.5 | BSD-3-Clause | The client's arrays of samples and spectra, the gateware's packet readers, the waterfall |
| Pillow | PyPI, 13.0.0 | MIT-CMU (HPND) | The waterfall's pictures, PNG and BMP |
| SciPy | PyPI, 1.18.1 | BSD-3-Clause | The waterfall's FFTs and windows (`scipy.fft`, `scipy.signal`) |
| pyserial | PyPI, 3.5 | BSD-3-Clause | The board's serial console, `console.py` |
| protobuf | PyPI, 7.36.2 | BSD-3-Clause | The runtime of `zesdr_pb2.py`, the protocol's Python code generated from `zesdr.proto`, for the radio server's Python client |
| websockets | PyPI, 17.4 | BSD-3-Clause | The radio server's Python client's WebSocket |
| cryptography | PyPI, 51.0.0 | Apache-2.0 OR BSD-3-Clause | The radio server's Python client's Ed25519 key |
| bcrypt | PyPI, 5.1.0 | Apache-2.0 | The key derivation of an OpenSSH key file with a passphrase, which `cryptography` calls when the radio server's Python client decrypts one |

## Not in the repository

The gateware is no source of this repository: `make gateware` takes a board's release of
[ZeSDR-gateware](https://github.com/ZeSDR/ZeSDR-gateware) (Apache-2.0), the one that
`ZESDR_RELEASE_PATH` and `VERSION` name, checked against its `SHA256SUMS`.

Software used from outside the repository is not stored here either: the board's toolchains,
the loader's ARM cross compiler, newlib's headers and `tclsh` among them, are the builder image's,
whose register is [ZeSDR-builder's](https://github.com/ZeSDR/ZeSDR-builder/blob/main/3rdparty.md);
the computer's OpenSSL, Boost and Protobuf with `protoc`, which `zesdr-play` is built with and
links, are set up as [the README](README.md) says.
