#
# Makefile: builds zesdr-server and its card, and their generated code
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

# Run from the project root as make zesdr-server, make zesdr-server-card,
# make zesdr-server-generate and make zesdr-client (or make -C
# target/zesdr-server in the builder image, its client and clean anywhere).
# Everything is built in the builder image, by its Go and its cross compiler,
# both on its PATH (GO, CROSS_CC), and no other Go; Go's build cache is the
# main checkout's cache's go-build (GO_CACHE), so that it outlives the
# container. The third-party modules are pinned by go.mod and go.sum and
# fetched once into GO_MODCACHE, the go-mod of the main checkout's cache
# (ZESDR_CACHE, which checkout.mk at the project's root works out, in a
# worktree too), which git ignores (modules); every build reads them there
# alone, offline (GO_ENV).
#
# Targets:
#   modules       the third-party modules fetched from Go's module mirror
#                 into GO_MODCACHE, each checked against the committed
#                 go.sum, which is what is trusted; once per pin set, the
#                 content of go.mod and go.sum (GO_MODULES). Every target
#                 that runs Go needs it.
#   generate      the generated code (GENERATED), made again when its
#                 source is newer; never committed (ARCH-098)
#   client        the Python client's two generated files alone,
#                 zesdr_pb2.py and zesdr_constants.py, by protoc and
#                 the gateware release's generator: no Go
#   zesdr-server  the board's binary, cmd/zesdr-server, the server alone,
#                 with cgo for ARMv7, linked statically against musl and
#                 without HTTP/2 (BOARD_TAGS), into $(OUT)/zesdr-server;
#                 it and check compile no-OS, from NO_OS's checkout
#   card          the card's directory, $(OUT)/card (ARCH-113): its
#                 AUTOEXEC.BAT, and zesdr-server/ with config.json and
#                 rootfs.sqfs, the container's root
#   check         go vet over the module, on this computer
#   clean
#
# The generated code (ARCH-098), each made again when its source is newer:
#   - the protocol's, from api/zesdr.proto: by protoc and protoc-gen-go,
#     built from the pinned google.golang.org/protobuf (the module's
#     tool), the Go package api; by protoc alone, Python's zesdr_pb2.py
#     for the client host/zesdr_client;
#   - the packet formats', from their descriptions by the generator of the
#     gateware release in GATEWARE_DIR (build/<BOARD>/gateware, unpacked
#     by make gateware), its go command: packet_types.go and a
#     NAME_format.go per format, in the package api, which every package
#     may use;
#   - the shared constants', by the same generator (its constants
#     command): zesdr_constants.go in the package internal/config, and
#     zesdr_constants.py for the client;
#   - the registers', internal/regs's csr.go: the release's go/regs/csr.go,
#     copied; the project's Makefile names the first board, whose registers
#     every board shares, and the server checks the running board's
#     addresses against it (ARCH-043).
# The *_DIR variables put them elsewhere: then the module's builds take the
# Go files from there through an overlay, and nothing is written into the
# tree (the tests'). VERSION is written into the program
# (-X main.version).
#
# The container's root, rootfs.sqfs, is made by mksquashfs from a tree put
# together in $(OUT)/card-root, anew at every build: the static binary as
# /usr/bin/zesdr-server with the link zesdr to it, the web root and the
# login's default pages below /usr/share/zesdr-server/ (www/ and pages/
# beside this Makefile, empty until they exist), and the mount points of
# every mount that config.json and zesdr-launch make, which a read-only
# root cannot make itself; every file root's, every time 0, every
# directory 0755 and every file readable by all and writable by root alone,
# whatever the builder's umask or the checkout's modes, so that one tree
# gives one image. The card's config.json and AUTOEXEC.BAT are card/'s
# as they are.

HERE      := $(abspath $(dir $(lastword $(MAKEFILE_LIST))))
ROOT      := $(abspath $(HERE)/../..)
OUT       ?= $(ROOT)/build/zesdr-server
VERSION   ?= unknown
GO        ?= go
CROSS_CC  ?= arm-buildroot-linux-musleabihf-gcc
PROTOC    ?= protoc
PYTHON    ?= python3
MKSQUASHFS ?= mksquashfs
GATEWARE_DIR ?= $(ROOT)/build/$(BOARD)/gateware
NO_OS     ?= $(HERE)/3rdparty/no-OS
include $(ROOT)/checkout.mk
GO_MODCACHE ?= $(ZESDR_CACHE)/go-mod
GO_CACHE    ?= $(ZESDR_CACHE)/go-build

# no-OS, which internal/radio/chip compiles through cgo (ARCH-097): the
# directories of its headers and of the sources that the package's
# noos_*.c files include. NO_OS names the submodule's checkout, read only
# (a worktree's has none: name the main checkout's). Its C is compiled for
# size, each function and datum in a section of its own, so that the
# board's static link (BOARD_LDFLAGS) leaves out what nothing calls
# (ARCH-096). go vet on this computer takes the same flags: one set, and
# it compiles the C as the board's build does.
NO_OS_DIRS := include drivers/api util drivers/rf-transceiver/ad9361 drivers/axi_core/axi_adc_core
CGO_CFLAGS := -Os -ffunction-sections -fdata-sections $(addprefix -I$(NO_OS)/,$(NO_OS_DIRS))

# The modules from GO_MODCACHE alone, as go.sum pins them: nothing is
# fetched by a build, and go.mod and go.sum are never rewritten.
GO_ENV    := GOMODCACHE=$(GO_MODCACHE) GOCACHE=$(GO_CACHE) GOFLAGS=-mod=readonly GOPROXY=off GOTOOLCHAIN=local \
             CGO_CFLAGS='$(CGO_CFLAGS)'
# The one fetch: Go's module mirror, each module checked against the committed
# go.sum, which is what is trusted (Go asks its checksum database only for a
# module that go.sum lacks, which no build then takes). A fetch that changes
# go.mod or go.sum fails before it marks anything, so that no mark is named by
# pins that are not the files'; GOFLAGS is emptied, so that none of the
# caller's reaches it. The modules stay read-only, as Go leaves them, so that
# no stray write changes what a build reads: Go checks a module against go.sum
# when it fetches it, not when a build reads it.
GO_FETCH  := GOMODCACHE=$(GO_MODCACHE) GOCACHE=$(GO_CACHE) GOFLAGS= GOPROXY=https://proxy.golang.org GOTOOLCHAIN=local
# What marks a pin set fetched: a copy of go.sum, named by the SHA-256 of
# go.mod and go.sum together, made by the fetch and by nothing else. It
# goes by their content alone, never by a file's time: every branch and
# worktree whose pins were fetched once, wherever, finds its own, and one
# whose pins were not fetches them, however old its files.
GO_PINS    := $(firstword $(shell cat $(HERE)/go.mod $(HERE)/go.sum | sha256sum))
GO_MODULES := $(GO_MODCACHE)/zesdr-server-$(GO_PINS).sum
# The board's processor: the Zynq-7000's Cortex-A9, ARMv7 with VFPv3.
BOARD_ENV := GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=1 CC=$(CROSS_CC)
LDFLAGS   := -s -w -X main.version=$(VERSION)
# The board's binary linked statically, by the cross compiler against
# musl's libc.a: the container's root holds no C library. The link drops
# every section that nothing reaches (--gc-sections), for its size
# (ARCH-096).
BOARD_LDFLAGS := $(LDFLAGS) -linkmode external -extldflags '-static -Wl,--gc-sections'
# The board's tags, for its size (ARCH-096): without net/http's HTTP/2
# (HTTPS and the WebSocket run over HTTP/1.1), with Go's own resolver
# in place of musl's (netgo: it reads the container's /etc/resolv.conf) and
# Go's own user lookups in place of libc's (osusergo). Inlining stays on
# (no -gcflags=all=-l) until a measurement on the board decides it.
BOARD_TAGS := nethttpomithttp2,netgo,osusergo

# The generated files, and where each is made. The formats' Go files are
# made together: packet_types.go stands for them all.
API_GO_DIR       ?= $(HERE)/api
API_PY_DIR       ?= $(ROOT)/host/zesdr_client/_pb
FORMATS_GO_DIR   ?= $(HERE)/api
CONFIG_GO_DIR    ?= $(HERE)/internal/config
CONSTANTS_PY_DIR ?= $(ROOT)/host/zesdr_client
REGS_GO_DIR      ?= $(HERE)/internal/regs
API_GO           := $(API_GO_DIR)/zesdr.pb.go
API_PY           := $(API_PY_DIR)/zesdr_pb2.py
FORMATS_GO       := $(FORMATS_GO_DIR)/packet_types.go
CONFIG_GO        := $(CONFIG_GO_DIR)/zesdr_constants.go
CONSTANTS_PY     := $(CONSTANTS_PY_DIR)/zesdr_constants.py
REGS_GO          := $(REGS_GO_DIR)/csr.go
GENERATED        := $(API_GO) $(FORMATS_GO) $(CONFIG_GO) $(API_PY) $(CONSTANTS_PY) $(REGS_GO)

# What the formats' generator reads, from the board's gateware release
# (GATEWARE_DIR), in its python/: the generator and the descriptions beside it,
# the formats' and the shared constants' alike. The register export's Go
# file, in the same release.
GENERATOR    := $(GATEWARE_DIR)/python
FORMATS_PY   := $(GENERATOR)/formats.py
DESCRIPTIONS := $(FORMATS_PY) $(shell find $(GENERATOR)/bitqan -name '*.py' 2>/dev/null)
SHARED       := $(DESCRIPTIONS)
EXPORTED_GO  := $(GATEWARE_DIR)/go/regs/csr.go

# The overlay that puts the Go files generated outside the tree in their
# places, for every go command below; none when they are generated in the
# tree. Each place is "the files:their package's directory"; a file not
# made yet is left out. go vet runs in
# each package's directory, so a package whose files are all generated
# (internal/regs, internal/config until their own code is written) has its
# directory made, empty, in the tree.
OVERLAY := $(if $(filter-out $(HERE)/%,$(API_GO_DIR) $(FORMATS_GO_DIR) $(CONFIG_GO_DIR) $(REGS_GO_DIR)),$(OUT)/overlay.json)
OVERLAY_PLACES := $(API_GO):api $(FORMATS_GO_DIR)/*_format.go:api $(FORMATS_GO):api \
                  $(CONFIG_GO):internal/config $(REGS_GO):internal/regs
COMMA := ,
define WRITE_OVERLAY
$(if $(OVERLAY),mkdir -p $(OUT) && { printf '{"Replace": {'; sep=; \
    for place in $(OVERLAY_PLACES); do \
        for file in $${place%:*}; do test -f "$$file" || continue; \
            mkdir -p "$(HERE)/$${place##*:}"; \
            printf '%s\n  "%s": "%s"' "$$sep" "$(HERE)/$${place##*:}/$${file##*/}" "$$file"; sep=$(COMMA); \
        done; \
    done; printf '\n}}\n'; } > $(OVERLAY))
endef
GO_FLAGS   := $(if $(OVERLAY),-overlay=$(OVERLAY))
GO_BUILD   := $(GO) build -trimpath -buildvcs=false $(GO_FLAGS)

PROTOC_GEN_GO := $(OUT)/protoc-gen-go

# The card: its source files, the tree of the container's root and the
# directory made; the mount points (ARCH-113): /media, /run/zesdr, /sys and
# the server's folder of the store zesdr-launch's (ARCH-135), the rest
# config.json's.
CARD_SOURCE := $(HERE)/card
CARD_ROOT   := $(OUT)/card-root
CARD        := $(OUT)/card
SHARE       := usr/share/zesdr-server
MOUNT_DIRS  := proc dev sys media run/zesdr persistent/apps/zesdr-server
MOUNT_FILES := etc/resolv.conf

.PHONY: modules generate client zesdr-server card check clean no-os

generate: $(GENERATED)
	$(WRITE_OVERLAY)

client: $(API_PY) $(CONSTANTS_PY)

zesdr-server: generate | no-os $(GO_MODULES)
	cd $(HERE) && $(GO_ENV) $(BOARD_ENV) $(GO_BUILD) -tags $(BOARD_TAGS) -ldflags "$(BOARD_LDFLAGS)" -o $(OUT)/zesdr-server ./cmd/zesdr-server

# The card's directory, made anew from the binary just built: the tree of
# the container's root, packed by mksquashfs with xz and ARM's branch
# filter (the board's kernel has both), then the card's two files.
card: zesdr-server
	rm -rf $(CARD_ROOT) $(CARD)
	install -D -m 755 $(OUT)/zesdr-server $(CARD_ROOT)/usr/bin/zesdr-server
	ln -s zesdr-server $(CARD_ROOT)/usr/bin/zesdr
	mkdir -p $(addprefix $(CARD_ROOT)/,$(MOUNT_DIRS) $(SHARE)/www $(SHARE)/pages $(dir $(MOUNT_FILES)))
	touch $(addprefix $(CARD_ROOT)/,$(MOUNT_FILES))
	for part in www pages; do if [ -d $(HERE)/$$part ]; then cp -R $(HERE)/$$part/. $(CARD_ROOT)/$(SHARE)/$$part/; fi; done
	mkdir -p $(CARD)/zesdr-server
	$(MKSQUASHFS) $(CARD_ROOT) $(CARD)/zesdr-server/rootfs.sqfs -quiet -noappend -all-root \
	    -all-time 0 -mkfs-time 0 -force-dir-mode 0755 -force-file-mode go-w,a+r -comp xz -Xbcj arm
	install -m 644 $(CARD_SOURCE)/config.json $(CARD)/zesdr-server/
	install -m 644 $(CARD_SOURCE)/AUTOEXEC.BAT $(CARD)/

check: generate | no-os $(GO_MODULES)
	cd $(HERE) && $(GO_ENV) $(GO) vet $(GO_FLAGS) ./...

# The modules of this tree's pin set, fetched unless its mark exists; the
# mark written once the fetch has ended well.
modules: $(GO_MODULES)

$(GO_MODULES):
	cd $(HERE) && $(GO_FETCH) $(GO) mod download
	@test "$$(cat $(HERE)/go.mod $(HERE)/go.sum | sha256sum | cut -d ' ' -f 1)" = "$(GO_PINS)" || \
	    { echo "go mod download changed go.mod or go.sum: commit them, then fetch again" >&2; exit 1; }
	install -D -m 644 $(HERE)/go.sum $@

# protoc-gen-go, from the pinned module, for this computer.
$(PROTOC_GEN_GO): $(GO_MODULES)
	cd $(HERE) && $(GO_ENV) $(GO) build -trimpath -o $@ google.golang.org/protobuf/cmd/protoc-gen-go

# The protocol's code: the Go package's import path given to protoc-gen-go
# (the .proto names none); Python's by protoc alone, so that the client
# needs no Go.
$(API_GO): $(HERE)/api/zesdr.proto $(PROTOC_GEN_GO)
	mkdir -p $(API_GO_DIR)
	$(PROTOC) -I $(HERE)/api --plugin=protoc-gen-go=$(PROTOC_GEN_GO) \
	    --go_out=$(API_GO_DIR) --go_opt=paths=source_relative,Mzesdr.proto=zesdr-server/api zesdr.proto

$(API_PY): $(HERE)/api/zesdr.proto
	mkdir -p $(API_PY_DIR)
	$(PROTOC) -I $(HERE)/api --python_out=$(API_PY_DIR) zesdr.proto

# The formats' Go files, all of them in one run.
$(FORMATS_GO): $(DESCRIPTIONS)
	$(PYTHON) $(FORMATS_PY) go --package api $(FORMATS_GO_DIR)

# The shared constants, for the server and for the Python client.
$(CONFIG_GO): $(SHARED)
	$(PYTHON) $(FORMATS_PY) constants go --package config $@

$(CONSTANTS_PY): $(SHARED)
	$(PYTHON) $(FORMATS_PY) constants python $@

# The registers', as the gateware's export wrote them. Without the
# release, its generator and its Go file are refused, saying how to get
# them.
$(REGS_GO): $(EXPORTED_GO)
	install -D -m 644 $< $@

$(FORMATS_PY) $(EXPORTED_GO):
	@echo "no $@: make gateware BOARD=<board> first" >&2; exit 1

# no-OS's checkout, which the cgo builds need.
no-os:
	@test -f $(NO_OS)/include/no_os_spi.h || \
	    { echo "no no-OS in $(NO_OS): git submodule update --init, or name it with NO_OS=" >&2; exit 1; }

clean:
	$(RM) -r $(OUT) $(HERE)/api/zesdr.pb.go $(ROOT)/host/zesdr_client/_pb/zesdr_pb2.py \
	    $(HERE)/api/packet_types.go $(HERE)/api/*_format.go $(HERE)/internal/config/zesdr_constants.go \
	    $(HERE)/internal/regs/csr.go $(ROOT)/host/zesdr_client/zesdr_constants.py

# The targets that run Go run in the builder image (ZESDR_BUILDER) alone;
# the client's files and clean run anywhere.
ifneq ($(filter-out client clean,$(or $(MAKECMDGOALS),$(.DEFAULT_GOAL))),)
ifeq ($(ZESDR_BUILDER),)
$(error the radio server is built in the builder image: make zesdr-server in the project's root)
endif
endif
