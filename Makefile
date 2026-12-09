#
# Makefile: builds ZeSDR: the loader, Linux, the radio server, the tools
#
# Copyright (c) 2026 Milosch Meriac <meriac@bitqan.ae>
#    developed at Bitqan Systems Design (bitqan.ae)
#         From Idea to Manufacturable Product
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#
# SPDX-License-Identifier: Apache-2.0
#

# The targets, from the repository's root. A target that builds for a board
# needs BOARD=<board>, one of ZESDR_BOARDS, and is refused without it: there
# is no default board (ARCH-126). What runs on the board, and its image, is
# built in the builder image, a container (podman) with the board's
# toolchains, which these targets run make in: sources, boot, linux,
# linux-dtb, legal-info, image, image-assemble and the radio server's
# (zesdr-server, -modules, -generate, -card). The computer's tools are built
# on the computer.
#
#   make, make help                   this list of the targets; make alone
#                                     builds and installs nothing
#   make depend                       the Ubuntu packages this computer
#                                     needs that are missing, installed with
#                                     sudo apt: podman, and what the
#                                     computer's tools are built with
#                                     (gnss-sdr's: make gnss-sdr-deps)
#   make builder                      the builder image, BUILDER_IMAGE,
#                                     pulled
#   make venv                         the Python environment .venv, with the
#                                     tools on its PATH, the Python client's
#                                     generated files, and every tool started
#                                     once with --help (ARCH-137)
#   make sources                      every download of the board's build,
#                                     into the cache: Linux's sources and
#                                     the radio server's Go modules
#   make gateware-download VERSION=<version>  the gateware's release of
#                                     VERSION from zesdr.org, of BOARD or of
#                                     every board, into ZESDR_RELEASE_PATH or
#                                     else the cache's gateware/; without
#                                     VERSION the releases' table
#   make gateware BOARD=<board>       the board's gateware release, unpacked
#                                     into build/<board>/gateware
#   make boot BOARD=<board>           the loader, build/<board>/boot/boot.bin
#                                     (DIAG=1: the diagnostics build)
#   make linux BOARD=<board>          Linux, build/linux, and the board's
#                                     device tree (DEBUG=1: the board's debug
#                                     build; REBUILD=<package> first)
#   make linux-dtb BOARD=<board>      the board's device tree alone
#   make legal-info                   the licences and sources of the
#                                     image's packages, every board's,
#                                     build/linux/legal-info
#   make zesdr-server                 the radio server, build/zesdr-server
#   make zesdr-server-modules         its Go modules, fetched once
#   make zesdr-server-generate        its generated code
#   make zesdr-client                 the Python client's generated files
#   make zesdr-server-card            the card's directory,
#                                     build/zesdr-server/card
#   make zesdr-server-install TO=<host>  the card's directory installed on a
#                                     running board
#   make image BOARD=<board>          every part, then the flash image,
#                                     build/<board>/boot.bin (DEBUG=1:
#                                     boot-debug.bin)
#   make image-assemble BOARD=<board> the flash image from its parts
#   make sdcard BOARD=<board>         the microSD card's zip: the image and
#                                     the radio server's card, build/<board>/
#                                     zesdr-sdcard-<board>-<version>.zip
#   make flash BOARD=<board> TO=<host>  the flash image written to a running
#                                     board over the network
#   make zesdr-play                   zesdr-play, into the environment
#   make zesdr-formats                the packet formats' reader for Python
#                                     with the tools' formats,
#                                     build/zesdr_formats.py
#                                     (ZESDR_FORMATS=<file> another)
#   make gnss-sdr                     gnss-sdr, into the environment
#   make gnss-sdr-deps                gnss-sdr's Ubuntu packages
#   make gnss-sdr-decode RECORDING=<prefix>  a GNSS recording decoded
#   make clean                        deletes build/
#   make clean_all                    deletes build/, the cache and .venv
#
#   ZESDR_RELEASE_PATH=<directory>    the directory of the gateware's
#                                     release files and their SHA256SUMS,
#                                     and VERSION=<version> the release's
#                                     version: both needed by every target
#                                     that takes the gateware, with no
#                                     default
#   WITHOUT="NAME ..."                features left out of the gateware
#                                     (ARCH-131): its own release, and its
#                                     own directory build/<board>/without-
#                                     <names>
#   BUILDER_IMAGE=<image>             the builder image the board's targets
#                                     run in
#   APT_FLAGS=-y                      apt's options for make depend

# The main checkout, the tree make runs in and the cache of downloads every
# worktree shares, the fetch of a download and the tree's version.
include checkout.mk

# The gateware release a target takes: the directory ZESDR_RELEASE_PATH
# names, which holds a tarball per board and version,
# zesdr-gateware-<board>-<version>.tar.bz2, each with its line in
# SHA256SUMS, and the version VERSION names. Both are given; there is no
# default, and nothing is downloaded. A target that takes the gateware is
# refused without them before anything runs.

# The boards (ZESDR_BOARDS), each a directory of Linux's external tree,
# named there with a dash for the underscore (BOARD_DASHED: antsdr-e200),
# as zynq-boot names it. The first in name order is the one whose gateware
# the radio server's register code and the Python client take
# (EXPORT_BOARD): every board's registers and formats are alike.
include target/zesdr-linux/boards.mk
EXPORT_BOARD  := $(firstword $(sort $(ZESDR_BOARDS)))
BOARD_TARGETS := gateware boot linux linux-dtb image image-assemble sdcard flash
ifneq ($(filter $(BOARD_TARGETS),$(MAKECMDGOALS)),)
ifeq ($(and $(filter 1,$(words $(BOARD))),$(filter $(ZESDR_BOARDS),$(BOARD))),)
$(error name the board: make $(firstword $(filter $(BOARD_TARGETS),$(MAKECMDGOALS))) BOARD=<board>, one of: $(ZESDR_BOARDS))
endif
endif
BOARD_DASHED := $(subst _,-,$(BOARD))
RELEASE_TARGETS := venv gateware boot linux linux-dtb image sdcard zesdr-formats zesdr-play \
                   zesdr-server zesdr-server-generate zesdr-server-card zesdr-client
ifneq ($(filter $(RELEASE_TARGETS),$(MAKECMDGOALS)),)
ifeq ($(and $(ZESDR_RELEASE_PATH),$(VERSION)),)
$(error no gateware release named: give ZESDR_RELEASE_PATH=<directory> and VERSION=<version>)
endif
endif

# The features a gateware build may leave out, in the gateware's order,
# which names its release and its directory: without-<names>, the names
# joined by dashes.
GATEWARE_FEATURES := iq_stream spectrum_engine downmixers net_test
ifneq ($(filter-out $(GATEWARE_FEATURES),$(WITHOUT)),)
$(error WITHOUT="$(WITHOUT)": not features of the gateware; one of: $(GATEWARE_FEATURES))
endif
SPACE        := $() $()
WITHOUT_LINE := $(filter $(WITHOUT),$(GATEWARE_FEATURES))
WITHOUT_NAME := $(if $(WITHOUT_LINE),without-$(subst $(SPACE),-,$(WITHOUT_LINE)))
BOARD_BUILD  := build/$(BOARD)$(if $(WITHOUT_NAME),/$(WITHOUT_NAME))

# The builder image (ZeSDR-builder), and the goals made in it. Given one of
# BUILDER_GOALS on the computer, make runs again in a container of the image
# with the same goals, make's own flags (-n, -k, -s, -B, -j and the like,
# BUILDER_FLAGS) and the variables given on the command line, and those of
# BUILDER_SETTINGS given in the environment, as the computer's user, on its
# network, HOME in the container's /tmp; nothing else of this file is read
# then, and nothing else of the environment reaches it. A terminal is the
# container's where make has one. In the container make runs under a shell
# (BUILDER_STOP) that passes INT, Ctrl-C, and TERM on to it as TERM, on which
# make ends the jobs under way, with or without a terminal, and exits with
# make's status. Bound at their own paths: the tree, git's common directory
# (git describe, the submodules), the cache, made first where missing, and the
# gateware release, read-only; a path that podman's --volume cannot take (a
# space, a colon) is refused. In the container ZESDR_BUILDER is set, and make
# runs as here.
BUILDER_IMAGE ?= ghcr.io/zesdr/zesdr-builder:0.4@sha256:5cff6e088a385afae22d17cf77225261f287cb33e23b7896e6a29abd3c587b61
BUILDER_GOALS := sources boot linux linux-dtb legal-info image image-assemble sdcard \
                 zesdr-server zesdr-server-modules zesdr-server-generate zesdr-server-card
BUILDER_SETTINGS := BOARD VERSION ZESDR_RELEASE_PATH WITHOUT DEBUG DIAG REBUILD
BUILDER_RUN   := $(if $(ZESDR_BUILDER),,$(filter $(BUILDER_GOALS),$(MAKECMDGOALS)))
ifneq ($(BUILDER_RUN),)
ifneq ($(filter-out $(BUILDER_GOALS),$(MAKECMDGOALS)),)
$(error make $(filter-out $(BUILDER_GOALS),$(MAKECMDGOALS)) runs on the computer and $(BUILDER_RUN) in the builder image: give them to make apart)
endif
BUILDER_PATHS := $(ZESDR_TREE) $(ZESDR_GIT) $(ZESDR_CACHE) $(CURDIR) $(ZESDR_RELEASE_PATH)
ifneq ($(or $(findstring :,$(BUILDER_PATHS)),$(word 2,$(CURDIR)),$(word 2,$(ZESDR_RELEASE_PATH))),)
$(error a path for the builder image holds a space or a colon, which podman cannot bind: $(BUILDER_PATHS))
endif
BUILDER_BINDS := $(foreach d,$(sort $(ZESDR_TREE) $(ZESDR_GIT) $(ZESDR_CACHE)),--volume $(d):$(d)) \
                 $(if $(ZESDR_RELEASE_PATH),--volume $(abspath $(ZESDR_RELEASE_PATH)):$(abspath $(ZESDR_RELEASE_PATH)):ro)
BUILDER_PASSED = $(or $(filter command line,$(origin $(1))),$(and $(filter $(1),$(BUILDER_SETTINGS)),$(filter environment,$(origin $(1)))))
BUILDER_VARS  := $(strip $(foreach v,$(sort $(.VARIABLES)),$(if $(call BUILDER_PASSED,$(v)),'$(v)=$(subst ','\'',$($(v)))')))
BUILDER_FLAGS  = $(if $(filter-out -%,$(firstword $(MAKEFLAGS))),-$(firstword $(MAKEFLAGS))) $(filter -j% -l%,$(MAKEFLAGS))
BUILDER_TTY   := $(if $(shell [ -t 0 ] && echo terminal),--interactive --tty)
BUILDER_STOP  := trap "kill -TERM \$$pid 2>/dev/null" INT TERM; make "$$@" & pid=$$!; \
                 wait $$pid; trap - INT TERM; wait $$pid

.PHONY: $(MAKECMDGOALS)
$(firstword $(MAKECMDGOALS)):
	+mkdir -p $(ZESDR_CACHE)
	+podman run --rm $(BUILDER_TTY) --network host --userns=keep-id --env HOME=/tmp \
	    $(BUILDER_BINDS) --workdir $(CURDIR) \
	    $(BUILDER_IMAGE) sh -c '$(BUILDER_STOP)' sh \
	    --no-print-directory $(strip $(BUILDER_FLAGS)) $(MAKECMDGOALS) $(BUILDER_VARS)

$(wordlist 2,$(words $(MAKECMDGOALS)),$(MAKECMDGOALS)): $(firstword $(MAKECMDGOALS))
	@:
else

# The gateware's tree, as the release holds it: the bitstream and ps7_init.tcl
# in bitstream/, the device tree's nodes in devicetree/, and the rest.
GATEWARE_RELEASE = zesdr-gateware-$(BOARD)$(if $(WITHOUT_NAME),-$(WITHOUT_NAME))-$(VERSION)
GATEWARE_ARCHIVE = $(ZESDR_RELEASE_PATH)/$(GATEWARE_RELEASE).tar.bz2
GATEWARE_OUT     = $(BOARD_BUILD)/gateware
GATEWARE_NEW     = $(GATEWARE_OUT).new
GATEWARE_BIT     = $(GATEWARE_OUT)/bitstream/zesdr.bit
PS7_INIT         = $(GATEWARE_OUT)/bitstream/ps7_init.tcl
CSR_DTSI         = $(GATEWARE_OUT)/devicetree/zesdr-csr.dtsi
BOOT_BIN         = $(BOARD_BUILD)/boot/boot.bin

# The Ubuntu packages of this computer: podman and uidmap, which run the
# builder image; the compiler and libraries of zesdr-play, protoc for it
# and the Python client; what the environment is made with; git, curl and
# bzip2 for the checkout, gnss-sdr's download and the gateware release.
PACKAGES := podman uidmap make git curl bzip2 g++ protobuf-compiler libprotobuf-dev \
            libssl-dev libboost-dev python3 python3-venv
DPKG_QUERY := $(shell command -v dpkg-query 2>/dev/null)
MISSING     = $(strip $(foreach p,$(PACKAGES),$(if $(filter installed,\
              $(shell dpkg-query -W -f='$${Status}\n' $(p) 2>/dev/null)),,$(p))))

# The Python environment: one, in the main checkout's root, which every
# worktree shares (VENV=). Its tools are links in its bin to the main
# checkout's files, on PATH while it is active and for every recipe here;
# VENV_LINKED alone needs no gateware.
VENV       ?= .venv
PYTHON     := $(VENV)/bin/python
VENV_LINKS := host/console.py host/gateware_release.py host/waterfall.py target/zynq-boot/host/bootgen/bootgen.py
VENV_LINKED := $(addprefix $(VENV)/bin/,$(notdir $(VENV_LINKS)))
VENV_TOOLS  := $(VENV_LINKED)
export PATH := $(abspath $(VENV))/bin:$(PATH)

# The radio server's Python client, importable wherever the environment is
# active: a .pth in its site-packages names the main checkout's host/ and
# the Python tree of EXPORT_BOARD's gateware, which holds the packets'
# modules the client reads with. The command line, zesdr, is linked into
# the environment's bin, and the shipped bands and GNSS settings into its
# share/zesdr (ARCH-120).
VENV_PTH   := $(VENV)/lib/$(shell python3 -c 'import sys; print(f"python{sys.version_info[0]}.{sys.version_info[1]}")')/site-packages/zesdr-host.pth
PTH_LINES  := $(ZESDR_CHECKOUT)/host $(ZESDR_CHECKOUT)/build/$(EXPORT_BOARD)/gateware/python
VENV_ZESDR := $(VENV)/bin/zesdr
VENV_SHARE := $(addprefix $(VENV)/share/zesdr/,bands.toml spectrumengine-gnss.toml downmixer-gnss-l1.toml)
VENV_CLIENT := $(addprefix $(ZESDR_CHECKOUT)/host/zesdr_client/,_pb/zesdr_pb2.py zesdr_constants.py)
VENV_TOOLS += $(VENV_PTH) $(VENV_ZESDR) $(VENV_SHARE) $(VENV_CLIENT)

# A link that leads anywhere but to its file in the main checkout, and a
# .pth that names other directories, are made again.
VENV_WANTED := $(VENV_ZESDR)=$(ZESDR_CHECKOUT)/host/zesdr \
               $(foreach f,$(VENV_LINKS),$(VENV)/bin/$(notdir $(f))=$(ZESDR_CHECKOUT)/$(f)) \
               $(foreach f,$(VENV_SHARE),$(f)=$(ZESDR_CHECKOUT)/host/share/$(notdir $(f)))
VENV_STALE  := $(shell for pair in $(VENV_WANTED); do \
                   link=$${pair%%=*}; file=$${pair#*=}; \
                   { test -e "$$link" || test -L "$$link"; } || continue; \
                   test "$$(realpath -m "$$link")" = "$$(realpath -m "$$file")" || echo "$$link"; \
               done)
ifneq ($(wildcard $(VENV_PTH)),)
VENV_STALE  += $(if $(filter-out $(PTH_LINES),$(shell cat $(VENV_PTH)))$(filter-out $(shell cat $(VENV_PTH)),$(PTH_LINES)),$(VENV_PTH))
endif

.PHONY: help depend builder venv sources clean clean_all gateware-download gateware boot linux linux-dtb legal-info image image-assemble sdcard flash \
        zesdr-play gnss-sdr gnss-sdr-deps gnss-sdr-decode zesdr-server zesdr-server-modules \
        zesdr-server-generate zesdr-client zesdr-formats zesdr-server-card zesdr-server-install $(VENV_STALE)

# make alone lists the targets: with no default board there is nothing it
# could build, and make depend would install packages (ARCH-126).
.DEFAULT_GOAL := help
help:
	@sed -n '/^# The targets, from/,/^#   APT_FLAGS/s/^# \{0,1\}//p' $(firstword $(MAKEFILE_LIST))

# The missing packages, installed by apt as root for the person who runs
# it: sudo asks for their password.
depend:
	$(if $(DPKG_QUERY),$(if $(MISSING),sudo apt install --no-install-recommends $(APT_FLAGS) $(MISSING),@echo "every Ubuntu package the build needs is installed" >&2),@echo "no dpkg-query: install these packages by hand: $(PACKAGES)" >&2; exit 1)

# The environment, brought up to date with requirements.txt by its own pip:
# made when missing, never refreshed by another target.
$(VENV):
	test -d $@ || python3 -m venv $@
	$@/bin/pip install -q -r requirements.txt
	touch $@

# The client's generated files, written in the main checkout from the
# release given here.
CLIENT_MAKE = $(MAKE) --no-print-directory -C $(ZESDR_CHECKOUT) zesdr-client VENV=$(abspath $(VENV)) \
              VERSION=$(VERSION) ZESDR_RELEASE_PATH=$(abspath $(ZESDR_RELEASE_PATH))

# make venv ends with the client's generated files brought up to date and
# every tool started once with --help (ARCH-137): one that cannot start
# fails it, named, with its last lines.
venv:
	$(MAKE) --no-print-directory -B $(VENV)
	$(MAKE) --no-print-directory $(filter-out $(VENV_CLIENT),$(VENV_TOOLS))
	$(CLIENT_MAKE)
	@for tool in $(VENV_LINKED) $(VENV_ZESDR); do \
	    out=$$($(PYTHON) $$tool --help 2>&1 < /dev/null > /dev/null) || { \
	        printf '%s\n' "$$out" | tail -n 5 >&2; \
	        echo "make venv: $$(basename $$tool) does not start" >&2; exit 1; }; \
	done

$(VENV_LINKED): $(VENV)/bin/%: | $(VENV)
	ln -sfr $(ZESDR_CHECKOUT)/$(filter %/$*,$(VENV_LINKS)) $@

$(VENV_ZESDR): | $(VENV)
	ln -sfr $(ZESDR_CHECKOUT)/host/zesdr $@

$(VENV_SHARE): $(VENV)/share/zesdr/%: | $(VENV)
	mkdir -p $(@D)
	ln -sfr $(ZESDR_CHECKOUT)/host/share/$* $@

# The client's generated files, which the .pth imports: made when missing.
$(VENV_CLIENT) &: | $(VENV)
	$(CLIENT_MAKE)

# The .pth, once the main checkout has EXPORT_BOARD's gateware.
$(VENV_PTH): | $(VENV)
	$(MAKE) --no-print-directory -C $(ZESDR_CHECKOUT) gateware BOARD=$(EXPORT_BOARD) VERSION=$(VERSION) \
	    ZESDR_RELEASE_PATH=$(abspath $(ZESDR_RELEASE_PATH)) WITHOUT=
	printf '%s\n' $(PTH_LINES) > $@

# A note when the requirements changed since the environment was made.
ifneq ($(wildcard $(VENV)),)
ifneq ($(shell test requirements.txt -nt $(VENV) && echo newer),)
$(warning requirements.txt changed since $(VENV) was made: 'make venv' updates it)
endif
endif

# make clean deletes build/ and leaves the cache; make clean_all deletes
# both and the environment, and runs in the main checkout alone, as the
# cache and the environment are every worktree's. Go leaves its modules
# read-only, so the cache is made writable before it is deleted.
ifneq ($(filter clean_all,$(MAKECMDGOALS)),)
ifneq ($(ZESDR_TREE),$(ZESDR_CHECKOUT))
$(error make clean_all runs in the main checkout alone, $(ZESDR_CHECKOUT): it deletes the cache that every worktree shares)
endif
endif

# The builder image, pulled: the board's targets pull it themselves when
# it is missing, and this brings it in before.
builder:
	podman pull $(BUILDER_IMAGE)

clean:
	rm -rf build

clean_all: clean
	if [ -d $(ZESDR_CACHE) ]; then chmod -R u+w $(ZESDR_CACHE); fi
	rm -rf $(ZESDR_CACHE) $(VENV)

# Every download of the board's build fetched into the cache, each part by
# its own Makefile and checked against its hashes, so that a build that
# follows needs no network: Linux's sources, one configuration for every
# board, and the radio server's modules, fetched by the image's Go. Nothing
# is compiled. gnss-sdr, a tool of the computer, fetches its own source.
SOURCES_LINUX = --no-print-directory -C target/zesdr-linux BOARD=$(EXPORT_BOARD) DEBUG=
sources:
	$(MAKE) $(SOURCES_LINUX) sources
	$(MAKE) $(SERVER_ARGS) modules

# The gateware's release from zesdr.org's index (ARCH-139): given VERSION,
# its tarball of BOARD, or of every board, fetched into ZESDR_RELEASE_PATH,
# else the cache's gateware/, checked against the index's SHA-256 and added
# to the directory's SHA256SUMS; given none, the releases' table, and a
# refusal. It runs on the computer, or where make runs in the builder image.
GATEWARE_DOWNLOADS = $(or $(ZESDR_RELEASE_PATH),$(ZESDR_CACHE)/gateware)
gateware-download:
	@$(if $(VERSION),python3 $(ZESDR_TREE)/host/gateware_release.py -o $(GATEWARE_DOWNLOADS) $(VERSION) \
	    $(or $(BOARD),$(ZESDR_BOARDS)),python3 $(ZESDR_TREE)/host/gateware_release.py && \
	    { echo "name the version: make gateware-download VERSION=<version>, one of the table's" >&2; exit 1; })

# The board's gateware, from its release in ZESDR_RELEASE_PATH at VERSION,
# refused when either is not given: checked against its line in SHA256SUMS,
# refused when it holds anything but files and directories below its own
# directory, or names another board, features or version, then unpacked
# into build/<board>/gateware, which it replaces whole.
gateware:
	@test -f $(GATEWARE_ARCHIVE) || { echo "no $(GATEWARE_ARCHIVE): the release $(GATEWARE_RELEASE) is not in ZESDR_RELEASE_PATH" >&2; exit 1; }
	@cd $(ZESDR_RELEASE_PATH) && grep -- " $(GATEWARE_RELEASE).tar.bz2$$" SHA256SUMS 2>/dev/null | sha256sum -c --quiet - || \
	    { echo "$(GATEWARE_ARCHIVE) does not match its line in SHA256SUMS" >&2; exit 1; }
	@! tar -tvjf $(GATEWARE_ARCHIVE) | grep -qv '^[-d]' && ! tar -tjf $(GATEWARE_ARCHIVE) | grep -qv '^$(GATEWARE_RELEASE)/' && \
	    ! tar -tjf $(GATEWARE_ARCHIVE) | grep -q '\(^\|/\)\.\.\(/\|$$\)' || \
	    { echo "$(GATEWARE_ARCHIVE) holds more than files below $(GATEWARE_RELEASE)/" >&2; exit 1; }
	@for mark in BOARD:$(BOARD) WITHOUT:$(subst $(SPACE),+,$(WITHOUT_LINE)) VERSION:$(VERSION); do \
	    found=$$(tar -xOjf $(GATEWARE_ARCHIVE) $(GATEWARE_RELEASE)/$${mark%%:*} | tr ' ' '+'); \
	    test "$$found" = "$${mark#*:}" || { echo "$(GATEWARE_ARCHIVE): its $${mark%%:*} is '$$found', not '$${mark#*:}'" >&2; exit 1; }; done
	rm -rf $(GATEWARE_NEW)
	mkdir -p $(GATEWARE_NEW)
	tar -xjf $(GATEWARE_ARCHIVE) -C $(GATEWARE_NEW) --strip-components=1
	rm -rf $(GATEWARE_OUT)
	mv $(GATEWARE_NEW) $(GATEWARE_OUT)
	@echo "gateware $(VERSION) for $(BOARD) in $(GATEWARE_OUT)" >&2

# The loader, zynq-boot (the submodule), built by its Makefile for the
# board from the gateware's ps7_init.tcl into build/<board>/boot; DIAG=1
# the diagnostics build into build/<board>/boot-diag. $(MAKE) in the
# recipe, so that make -n shows zynq-boot's too.
BOOT_ARGS = --no-print-directory -C target/zynq-boot BOARD=$(BOARD_DASHED) \
            PS7_INIT=$(abspath $(PS7_INIT)) BUILD_ROOT=$(abspath $(BOARD_BUILD))$(if $(filter 1,$(DIAG)), DIAG=1)

boot: gateware
	$(MAKE) $(BOOT_ARGS) boot

# Linux, built by Buildroot (target/zesdr-linux) into build/linux, one build
# for every board, and the board's device tree with its gateware's nodes,
# zynq-<board>.dtb beside the other boards' (DEBUG=1: the board's own debug
# build, build/<board>/linux-debug); REBUILD=<package> builds one Buildroot
# package again first. linux-dtb: the device tree alone, with the built
# kernel tree. A build without features has its device tree in its own
# directory, beside its image (ARCH-130).
LINUX_ARGS = BOARD=$(BOARD) CSR_DTSI=$(abspath $(CSR_DTSI))$(if $(WITHOUT_LINE), DTB_DIR=$(abspath $(BOARD_BUILD)))

linux: gateware
	$(MAKE) --no-print-directory -C target/zesdr-linux $(LINUX_ARGS) $(if $(REBUILD),$(addsuffix -rebuild,$(REBUILD)) all)

linux-dtb: gateware
	$(MAKE) --no-print-directory -C target/zesdr-linux $(LINUX_ARGS) dtb

# Buildroot's licence report of the image's packages, one configuration for
# every board, written anew into build/linux/legal-info: manifest.csv, each
# package with its licence, and each package's source, patches and licence
# texts, fetched into the cache where missing. The GPL parts' sources.
legal-info:
	$(MAKE) $(SOURCES_LINUX) legal-info

# The computer's tools: zesdr-play (C++), built with the formats of
# EXPORT_BOARD's gateware and copied into the environment; gnss-sdr, built
# from its release tarball with every front end off, into the environment,
# its Ubuntu packages installed by gnss-sdr-deps, and a recording decoded by
# it with gnss-sdr-decode (RECORDING=<prefix>, zesdr-play's take).
EXPORT_ARGS = BOARD=$(EXPORT_BOARD) VERSION=$(VERSION) WITHOUT=

# The packet formats' reader for Python with the formats of the tools'
# files (zesdr-play's spectra among them), which the release's own
# python/zesdr_formats.py lacks: from EXPORT_BOARD's generator, into
# ZESDR_FORMATS.
ZESDR_FORMATS ?= build/zesdr_formats.py

zesdr-formats: | $(VENV_TOOLS)
	$(MAKE) --no-print-directory gateware $(EXPORT_ARGS)
	$(PYTHON) build/$(EXPORT_BOARD)/gateware/python/formats.py --tools tools python $(ZESDR_FORMATS)

zesdr-play: | $(VENV_TOOLS)
	$(MAKE) --no-print-directory gateware $(EXPORT_ARGS)
	$(MAKE) --no-print-directory -C tools/zesdr-play VENV=$(abspath $(VENV)) \
	    GATEWARE_DIR=$(abspath build/$(EXPORT_BOARD)/gateware)

gnss-sdr: | $(VENV_LINKED)
	$(MAKE) --no-print-directory -C tools/gnss-sdr VENV=$(abspath $(VENV))

gnss-sdr-deps:
	$(MAKE) --no-print-directory -C tools/gnss-sdr deps

gnss-sdr-decode:
	$(MAKE) --no-print-directory -C tools/gnss-sdr decode VENV=$(abspath $(VENV)) RECORDING=$(abspath $(RECORDING))

# The radio server (target/zesdr-server), built by its Makefile with the
# builder image's Go and cross compiler, from its third-party modules as
# go.sum pins them, fetched once into the cache's go-mod, into
# build/zesdr-server, with this checkout's version and EXPORT_BOARD's
# gateware:
#   zesdr-server-modules    the modules fetched; a build after it needs no
#                           network
#   zesdr-server            the board's binary, build/zesdr-server/
#                           zesdr-server
#   zesdr-server-generate   the generated code: from the protocol
#                           (api/zesdr.proto), the gateware's generator and
#                           its register package
#   zesdr-client            the Python client's generated files alone
#   zesdr-server-card       the card's directory, build/zesdr-server/card
#                           (ARCH-113)
#   zesdr-server-install    the card's directory put on a running board's
#                           card, TO=<host>, by its install.sh over SSH;
#                           REPLACE=config and REPLACE=autoexec replace the
#                           card's config.json and AUTOEXEC.BAT
REPLACE   ?=
SERVER_ARGS = --no-print-directory -C target/zesdr-server VERSION=$(ZESDR_VERSION) BOARD=$(EXPORT_BOARD) \
              GATEWARE_DIR=$(abspath build/$(EXPORT_BOARD)/gateware)
SERVER_CARD ?= build/zesdr-server/card
SERVER_INSTALL = target/zesdr-server/card/install.sh
SERVER_GATEWARE = $(MAKE) --no-print-directory gateware $(EXPORT_ARGS)

zesdr-server:
	$(SERVER_GATEWARE)
	$(MAKE) $(SERVER_ARGS) zesdr-server

zesdr-server-modules:
	$(MAKE) $(SERVER_ARGS) modules

zesdr-server-generate:
	$(SERVER_GATEWARE)
	$(MAKE) $(SERVER_ARGS) generate

zesdr-client:
	$(SERVER_GATEWARE)
	$(MAKE) $(SERVER_ARGS) client

zesdr-server-card:
	$(SERVER_GATEWARE)
	$(MAKE) $(SERVER_ARGS) card

# The card's directory goes to the board's home as card/, which the
# install script takes and removes; the script itself is read from
# standard input.
zesdr-server-install:
	@test -n "$(TO)" || { echo "name the board: make zesdr-server-install TO=zesdr-XXXX.local" >&2; exit 1; }
	@test -f $(SERVER_CARD)/zesdr-server/rootfs.sqfs || \
	    { echo "no $(SERVER_CARD): run 'make zesdr-server-card' first" >&2; exit 1; }
	ssh zesdr@$(TO) 'rm -rf card'
	scp -q -r $(SERVER_CARD) zesdr@$(TO):card
	ssh zesdr@$(TO) sh -s -- $(addprefix --replace-,$(REPLACE)) < $(SERVER_INSTALL)

# The image, build/<board>/boot.bin, for the flash and a card, put together by
# bootgen from the parts as the layout file names them
# (target/zesdr-image/flash.yaml): the loader, the bitstream, the board's
# device tree, Linux's root file system and kernel. The layout is the same for
# every board, the board's device tree and Linux's images placeholders, @DTB@
# and @LINUX@: it is written for the build into its directory, build/<board>,
# beside its parts, whose paths it gives from there. A build without features
# has its own directory and its own device tree there. Linux's kernel and root
# file system, every board's (ARCH-130), are copied into the build's own
# images/ (images-debug/) where they differ, and the image is put together
# from those copies: another board's make linux, which writes Linux's images
# again, leaves this board's image up to date. image-assemble makes it again
# whenever a part is newer, and make image builds every part first, each a
# make of its own. DEBUG=1: the debug image, build/<board>/boot-debug.bin,
# with the board's Linux debug build.
IMAGE_KIND    = $(if $(filter 1,$(DEBUG)),-debug)
FLASH_IMAGE   = $(BOARD_BUILD)/boot$(IMAGE_KIND).bin
FLASH_SOURCE  = target/zesdr-image/flash$(IMAGE_KIND).yaml
FLASH_LAYOUT  = $(BOARD_BUILD)/flash$(IMAGE_KIND).yaml
IMAGE_DTB     = zynq-$(BOARD_DASHED).dtb
LINUX_IMAGES  = $(if $(filter 1,$(DEBUG)),build/$(BOARD)/linux-debug,build/linux)/images
LINUX_PARTS   = $(addprefix $(LINUX_IMAGES)/,rootfs.cramfs zImage)
IMAGE_LINUX   = images$(IMAGE_KIND)
IMAGE_DTB_AT  = $(if $(WITHOUT_LINE),$(BOARD_BUILD),$(LINUX_IMAGES))/$(IMAGE_DTB)
IMAGE_PARTS   = $(BOOT_BIN) $(GATEWARE_BIT) $(IMAGE_DTB_AT) $(addprefix $(BOARD_BUILD)/$(IMAGE_LINUX)/,rootfs.cramfs zImage)
# From the layout's directory, BOARD_BUILD, back to the repository's root.
IMAGE_ROOT    = $(subst $(SPACE),/,$(foreach d,$(subst /, ,$(BOARD_BUILD)),..))

$(FLASH_IMAGE): $(FLASH_LAYOUT) $(IMAGE_PARTS)
	python3 target/zynq-boot/host/bootgen/bootgen.py build $(FLASH_LAYOUT)

$(FLASH_LAYOUT): $(FLASH_SOURCE) Makefile
	mkdir -p $(@D)
	sed -e 's|@DTB@|$(IMAGE_ROOT)/$(IMAGE_DTB_AT)|g' -e 's|@LINUX@|$(IMAGE_LINUX)|g' $< > $@

# A part is made by its own target, never as a prerequisite of the image.
$(IMAGE_PARTS):
	@echo "no $@: run 'make image' (or the part's own target)" >&2; exit 1

# Linux's images copied first, each only where it differs (install -C keeps
# the time of a file that is the same), then the image from its parts.
image-assemble:
	@for part in $(LINUX_PARTS); do test -f $$part || \
	    { echo "no $$part: run 'make image' (or 'make linux')" >&2; exit 1; }; done
	install -C -D -m 644 -t $(BOARD_BUILD)/$(IMAGE_LINUX) $(LINUX_PARTS)
	$(MAKE) --no-print-directory $(FLASH_IMAGE)

image:
	$(MAKE) --no-print-directory boot
	$(MAKE) --no-print-directory linux
	$(MAKE) --no-print-directory image-assemble

# A board's microSD card (ARCH-113, -136), made anew: the image and the radio
# server's card built first, then put together in build/<board>/sdcard, the
# image as BOOT.BIN beside the server's AUTOEXEC.BAT and zesdr-server/, and
# packed by Python's zipfile into one zip, to unpack at the root of a FAT32
# card. It is named as the gateware's release it is built from, sdcard for
# gateware: zesdr-sdcard-<board>[-without-<names>]-<version>.zip. DEBUG=1: the
# debug image, the zip's name with -debug before the version.
SDCARD_DIR = $(BOARD_BUILD)/sdcard$(IMAGE_KIND)
SDCARD_ZIP = $(BOARD_BUILD)/zesdr-sdcard-$(BOARD)$(if $(WITHOUT_NAME),-$(WITHOUT_NAME))$(IMAGE_KIND)-$(VERSION).zip

sdcard:
	$(MAKE) --no-print-directory image
	$(MAKE) --no-print-directory zesdr-server-card
	rm -rf $(SDCARD_DIR) $(SDCARD_ZIP)
	mkdir -p $(SDCARD_DIR)
	install -m 644 $(FLASH_IMAGE) $(SDCARD_DIR)/BOOT.BIN
	cp -R $(SERVER_CARD)/. $(SDCARD_DIR)/
	cd $(SDCARD_DIR) && python3 -m zipfile -c $(abspath $(SDCARD_ZIP)) BOOT.BIN AUTOEXEC.BAT zesdr-server

# The image written to a running board over the network, TO=<host>: refused
# when a part is newer than the image, and when the board's device tree's
# first compatible is not the image's board's (ARCH-126); copied with scp,
# the card ejected (zesdr-launch eject, ARCH-135), written by fw_update,
# which rewrites only the blocks that differ, then a reboot.
BOARD_COMPATIBLE = $(shell sed -n 's/^\tcompatible = "\([^"]*\)".*/\1/p' \
                     target/zesdr-linux/external/board/$(BOARD_DASHED)/zynq-$(BOARD_DASHED).dts)

flash: | $(VENV_LINKED)
	@test -f $(FLASH_IMAGE) || { echo "no $(FLASH_IMAGE): run 'make image' first" >&2; exit 1; }
	@$(MAKE) --no-print-directory -q $(FLASH_IMAGE) 2>/dev/null || \
	    { echo "$(FLASH_IMAGE) is older than its parts, or one is missing: run 'make image-assemble' (or 'make image')" >&2; exit 1; }
	@test -n "$(TO)" || { echo "name the board: make flash BOARD=$(BOARD) TO=zesdr-XXXX.local" >&2; exit 1; }
	@found=$$(ssh zesdr@$(TO) "tr '\\000' '\\n' < /proc/device-tree/compatible | head -n 1"); \
	    test "$$found" = "$(BOARD_COMPATIBLE)" || { echo "$(TO) is $${found:-no board that answers}, not $(BOARD_COMPATIBLE) the image is for: nothing written" >&2; exit 1; }
	scp -q $(FLASH_IMAGE) zesdr@$(TO):boot.bin
	ssh zesdr@$(TO) 'sudo zesdr-launch eject && sudo fw_update -d boot -m /persistent boot.bin && sudo reboot'

endif
