#
# Makefile: builds Linux for the board with Buildroot: its tarball
# fetched with curl, checked and unpacked, then the kernel and the root
# filesystem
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


# Run from the project root in the builder image (make -C
# target/zesdr-linux BOARD=<board>; the project's Makefile calls it for make
# linux and make linux-dtb, with its BOARD). The board is always named, as
# the project's Makefile names it (antsdr_e200). One Buildroot
# configuration, zesdr_defconfig, builds the kernel and the root filesystem,
# which are the same on every board, from the files in the external tree's
# board/common; each board's directory,
# board/<board> with a dash for the underscore (BOARD_DASHED), holds its
# device tree, zynq-<BOARD_DASHED>.dts, and its debug build's kernel
# fragment. A board's DTB is compiled from its .dts, board/common's
# zynq-zesdr.dtsi and its gateware's CSR nodes with the built kernel's
# tree, by this Makefile and not by Buildroot, so that each board's DTB
# takes its own gateware's nodes. Every download goes
# into the main checkout's cache (ZESDR_CACHE, which checkout.mk at the
# project's root works out, in a worktree too), the rest below the
# project's build/:
#
#   $(ZESDR_CACHE)/linux    every source file: Buildroot's tarball, fetched
#                           and checked against BUILDROOT_SHA256, the
#                           packages by Buildroot, each checked against its
#                           hash
#   build/buildroot-<ver>   Buildroot, unpacked from its release tarball
#   build/linux             the build, every board's (DEBUG=1:
#                           build/<board>/linux-debug, with early printk on
#                           the board's console, never a production image)
#   build/linux/images      zImage, rootfs.cramfs and each board's DTB,
#                           zynq-<BOARD_DASHED>.dtb
#
# Targets: all (the default: Buildroot, the build, the board's DTB), dtb (the
# board's device tree alone), buildroot (its tarball alone), sources (every
# package's source, fetched), menuconfig, linux-menuconfig,
# busybox-menuconfig, legal-info (Buildroot's licence report of the image's
# packages), clean, and <package>-rebuild: one Buildroot package built again
# (busybox-rebuild), before all puts it into the images.

# Buildroot's release tarball, the one download this Makefile fetches
# itself: Buildroot pins every package it builds by the hashes of its own
# .hash files, and BR2_DOWNLOAD_FORCE_CHECK_HASHES refuses a download
# without one; the kernel's version is pinned in the external tree's
# patches/linux/linux.hash.
BUILDROOT_VERSION := 2026.02.3
BUILDROOT_URL     := https://buildroot.org/downloads/buildroot-$(BUILDROOT_VERSION).tar.xz
BUILDROOT_SHA256  := 5a59e7501b0b4ec52c41f4bfa79412320e0b37eae5f719605a258e8d0c6fc7fb
# The boards, as the project's Makefile names them (boards.mk). One of
# them, and no other name, is taken (ARCH-126).
include boards.mk
ifeq ($(and $(filter 1,$(words $(BOARD))),$(filter $(ZESDR_BOARDS),$(BOARD))),)
$(error name the board: make -C target/zesdr-linux BOARD=<board>, one of: $(ZESDR_BOARDS))
endif
DEFCONFIG         := zesdr_defconfig
BOARD_DASHED      := $(subst _,-,$(BOARD))

ROOT      := $(abspath ../..)
HERE      := $(abspath .)
EXTERNAL  := $(HERE)/external
DEBUG     ?=
DEBUG_BUILD := $(filter 1,$(DEBUG))
BR_DIR    := $(ROOT)/build/buildroot-$(BUILDROOT_VERSION)
OUT       ?= $(ROOT)/build/$(if $(DEBUG_BUILD),$(BOARD)/linux-debug,linux)
include $(ROOT)/checkout.mk
# Buildroot's download directory, which it takes from the environment.
export BR2_DL_DIR := $(ZESDR_CACHE)/linux
# The kernel's version line names who built it and where: the same for
# every build, not the builder's login and host.
export KBUILD_BUILD_USER := zesdr
export KBUILD_BUILD_HOST := zesdr-linux

BR_TARBALL := $(BR2_DL_DIR)/buildroot/buildroot-$(BUILDROOT_VERSION).tar.xz

# Every target but clean runs in the builder image (ZESDR_BUILDER), whose
# Linux toolchain Buildroot takes as its external toolchain: made by the
# Buildroot this file pins, with the headers of the kernel the defconfig
# builds, as the image says (ZESDR_BUILDER_BUILDROOT,
# ZESDR_BUILDER_HEADERS). A build directory keeps the image it was built in
# (BUILDER_STAMP), and is refused in another, or when it has none: its
# packages would mix two toolchains.
KERNEL_VERSION := $(shell sed -n 's/^BR2_LINUX_KERNEL_CUSTOM_VERSION_VALUE="\(.*\)"/\1/p' \
                    $(EXTERNAL)/configs/$(DEFCONFIG))
BUILDER_STAMP  := $(OUT)/.zesdr-builder
ifneq ($(filter-out clean,$(or $(MAKECMDGOALS),all)),)
ifeq ($(ZESDR_BUILDER),)
$(error Linux is built in the builder image: make linux BOARD=$(BOARD) in the project's root)
endif
ifneq ($(ZESDR_BUILDER_BUILDROOT) $(ZESDR_BUILDER_HEADERS),$(BUILDROOT_VERSION) $(KERNEL_VERSION))
$(error the builder image $(ZESDR_BUILDER) holds a toolchain of Buildroot $(ZESDR_BUILDER_BUILDROOT) with the headers of Linux $(ZESDR_BUILDER_HEADERS); this build takes Buildroot $(BUILDROOT_VERSION) and Linux $(KERNEL_VERSION))
endif
ifneq ($(wildcard $(OUT)/.config),)
ifneq ($(shell cat $(BUILDER_STAMP) 2>/dev/null),$(ZESDR_BUILDER))
$(error $(OUT) was built $(if $(wildcard $(BUILDER_STAMP)),in the builder image $(shell cat $(BUILDER_STAMP)),with another toolchain), not in $(ZESDR_BUILDER): make clean first)
endif
endif
endif
BR_MAKE     = $(MAKE) --no-print-directory -C $(BR_DIR) O=$(OUT) BR2_EXTERNAL=$(EXTERNAL)

# The board's directory in the external tree, and its debug build's
# additions to the kernel (zynq-boot's DC-ARCH-BOOT-012): early printk on
# its console's UART.
BOARD_DIR      := $(EXTERNAL)/board/$(BOARD_DASHED)
DEBUG_FRAGMENT := $(BOARD_DIR)/linux-debug.config

.PHONY: all dtb buildroot sources menuconfig linux-menuconfig busybox-menuconfig legal-info clean

# The packages whose sources are in this project (fw-update, zesdr-launch,
# zynq-memspeed and zynq-boot-done in the external tree), not downloaded:
# rebuilt every time, as Buildroot does not notice a change to them.
LOCAL_PACKAGES := fw-update zesdr-launch zynq-memspeed zynq-boot-done
# The kernel's configuration (linux.config) and BusyBox's fragment are
# Buildroot's to track: its kconfig rules configure and build the package
# again when either is newer than the package's configuration. The board's
# DTB is this Makefile's: after Buildroot, its .dts, the shared .dtsi and
# its gateware's CSR nodes are installed into the kernel's tree, each only
# where it differs (install -C keeps the time of a file that is the same),
# and the kernel's per-file target compiles the DTB, in seconds, when one
# of them changed; it is installed into images/.
DTB_NAME      := zynq-$(BOARD_DASHED).dtb
DTS           := $(BOARD_DIR)/zynq-$(BOARD_DASHED).dts
COMMON_DTSI   := $(EXTERNAL)/board/common/zynq-zesdr.dtsi
# The board's gateware's CSR nodes, generated by its build (REQ-DEV-006),
# and where its DTB is installed: the full build's, beside the other
# boards' in images/. A build without features (ARCH-130, -131) is given
# both by the project's Makefile: its own CSR nodes, its own directory.
CSR_DTSI      ?= $(ROOT)/build/$(BOARD)/gateware/devicetree/zesdr-csr.dtsi
DTB_DIR       ?= $(OUT)/images
# The kernel's build directory is the pinned version's, by its name from
# the defconfig, never the first directory a pattern finds (one left from
# another version).
KERNEL_VERSION := $(shell sed -n 's/^BR2_LINUX_KERNEL_CUSTOM_VERSION_VALUE="\(.*\)"$$/\1/p' \
                    $(EXTERNAL)/configs/$(DEFCONFIG))
BUILT_DTB     := $(DTB_DIR)/$(DTB_NAME)
KERNEL_TREE    = $(wildcard $(OUT)/build/linux-$(KERNEL_VERSION))
KERNEL_DTS     = $(KERNEL_TREE)/arch/arm/boot/dts
# In a variable, as BR_MAKE: a literal $(MAKE) in the recipe below would
# make `make -n` run the whole shell block.
DTB_MAKE       = $(MAKE) --no-print-directory dtb
# The kernel's make is given no variable of this make's command line
# (MAKEFLAGS empty): a VERSION there would replace the kernel's own.
KERNEL_MAKE    = MAKEFLAGS= PATH=$(OUT)/host/bin:$$PATH $(MAKE) --no-print-directory -C $(KERNEL_TREE) \
                 ARCH=arm CROSS_COMPILE=$(OUT)/host/bin/arm-buildroot-linux-musleabihf-

# Without the board's gateware there is no device tree to make: checked
# before Buildroot runs. The root's os-release takes this tree's version,
# ZESDR_VERSION (BR2_VERSION_FULL), one for every board.
all: $(CSR_DTSI) $(OUT)/.config
	$(BR_MAKE) BR2_VERSION_FULL=$(ZESDR_VERSION) $(addsuffix -rebuild,$(LOCAL_PACKAGES))
	$(BR_MAKE) BR2_VERSION_FULL=$(ZESDR_VERSION)
	$(DTB_MAKE)

$(CSR_DTSI):
	@echo "no $@: make gateware BOARD=$(BOARD) first" >&2; exit 1

# The board's DTB alone, with the built kernel tree (make linux-dtb in the
# project root): into images/ (DTB_DIR), for bootgen.
dtb: $(CSR_DTSI)
	@test -n "$(KERNEL_TREE)" || { echo "no kernel built in $(OUT): make linux first" >&2; exit 1; }
	install -C -m 644 $(DTS) $(COMMON_DTSI) $(KERNEL_DTS)/
	install -C -m 644 $(CSR_DTSI) $(KERNEL_DTS)/zesdr-csr.dtsi
	$(KERNEL_MAKE) $(DTB_NAME)
	install -D -m 644 $(KERNEL_DTS)/$(DTB_NAME) $(BUILT_DTB)

# Buildroot's tarball, against BUILDROOT_SHA256.
buildroot:
	$(call ZESDR_FETCH,$(BUILDROOT_URL),$(BUILDROOT_SHA256),$(BR_TARBALL))

$(BR_TARBALL): | buildroot

# Every package of the configuration, fetched by Buildroot against its
# hashes, into the cache.
sources: $(OUT)/.config
	$(BR_MAKE) source

$(BR_DIR)/Makefile: $(BR_TARBALL)
	mkdir -p $(ROOT)/build
	tar -xJf $< -C $(ROOT)/build
	touch $@

# The configuration from the defconfig, after the image's stamp; the debug
# build adds the board's kernel fragment with early printk on its console.
$(OUT)/.config: $(EXTERNAL)/configs/$(DEFCONFIG) $(BR_DIR)/Makefile
	mkdir -p $(OUT) && echo '$(ZESDR_BUILDER)' > $(BUILDER_STAMP)
	$(BR_MAKE) $(DEFCONFIG)
	$(if $(DEBUG_BUILD),sed -i 's|^BR2_LINUX_KERNEL_CONFIG_FRAGMENT_FILES=.*|BR2_LINUX_KERNEL_CONFIG_FRAGMENT_FILES="$(DEBUG_FRAGMENT)"|' $@ && $(BR_MAKE) olddefconfig)

menuconfig linux-menuconfig busybox-menuconfig: $(OUT)/.config
	$(BR_MAKE) $@

# Buildroot's legal-info for the image's configuration, written anew into
# $(OUT)/legal-info: manifest.csv, the target's packages with their
# licences, and each package's source, patches and licence texts. A source
# not yet in the cache is fetched, as a build would.
legal-info: $(OUT)/.config
	$(BR_MAKE) $@

# One package built again, by Buildroot's own target (the project's
# make linux REBUILD=<package> runs it before all).
%-rebuild: $(OUT)/.config
	$(BR_MAKE) $@

clean:
	rm -rf $(OUT)
