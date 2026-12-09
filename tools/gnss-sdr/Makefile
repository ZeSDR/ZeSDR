#
# Makefile: gnss-sdr built from its release tarball to decode the
# downmixers' recordings offline: every front end off, files alone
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

# Run from the project root as make gnss-sdr (or make -C tools/gnss-sdr).
# The download goes into the main checkout's cache (ZESDR_CACHE, which
# checkout.mk at the project's root works out, in a worktree too), the
# rest below the project's build/:
#
#   $(ZESDR_CACHE)/gnss-sdr           the release tarball, fetched with
#                                     curl and checked against
#                                     GNSS_SDR_SHA256
#   build/gnss-sdr/gnss-sdr-<ver>     the source, unpacked
#   build/gnss-sdr/build              CMake's build (cmake.log: its output)
#
# and gnss-sdr and volk_gnsssdr_profile into the environment's bin
# ($(VENV)/bin).
#
# A verification tool, optional and in no production code (REQ-HOST-002):
# built only by its own target.
#
# Targets: all (the default: check, sources, configure, build, install),
# check (the Ubuntu packages it builds on are installed: never installs
# them, names what is missing), deps (the missing ones installed by sudo
# apt, run by hand), sources, configure, build, install, clean;
# and for a recording, RECORDING=<prefix> (zesdr-play's -p PREFIX):
#
#   config   the receiver's configuration, tools/gnss-sdr/gnss-sdr.conf
#            and the files it includes, flattened by the C preprocessor
#            into <prefix>.gnss-sdr/gnss-sdr.conf, with the files' names
#            and that directory filled in; the recording must be at one
#            rate (zesdr-play's common_rate = true), its three files
#            of one size; a directory that holds an earlier decode's
#            gnss-sdr.log is refused, never written over
#   decode   config, then gnss-sdr on all three in one run, its output in
#            <prefix>.gnss-sdr (gnss-sdr.log, the positions, the tracking
#            files); at the lowest priority, nice NICE (19)

HERE    := $(abspath $(dir $(lastword $(MAKEFILE_LIST))))
ROOT    := $(abspath $(HERE)/../..)
VENV    ?= $(ROOT)/.venv
# The one download of the build, GitHub's archive of the release's tag:
# everything else comes from Ubuntu's packages (PACKAGES below).
GNSS_SDR_VERSION := 0.0.22
GNSS_SDR_URL     := https://github.com/gnss-sdr/gnss-sdr/archive/refs/tags/v$(GNSS_SDR_VERSION).tar.gz
GNSS_SDR_SHA256  := 322dd4eb0d2de914478b2d7df53ef6b40b31765e20050ad7e81c0f3eff5efe12
include $(ROOT)/checkout.mk
DL      := $(ZESDR_CACHE)/gnss-sdr
OUT     := $(ROOT)/build/gnss-sdr
TARBALL := $(DL)/gnss-sdr-$(GNSS_SDR_VERSION).tar.gz
SRC     := $(OUT)/gnss-sdr-$(GNSS_SDR_VERSION)
BUILD   := $(OUT)/build
JOBS    ?= $(shell nproc)
# gnss-sdr's priority in decode: it takes every core for as long as a decode
# lasts, and gives way to whatever else runs on the computer.
NICE    ?= 19
SHELL   := /bin/bash
.SHELLFLAGS := -o pipefail -c

# Ubuntu 26.04's packages it builds on; with them CMake finds every
# library and downloads none.
# The receiver's configuration and a recording's files.
CONF      := $(ROOT)/tools/gnss-sdr/gnss-sdr.conf
RECORDING_ABS = $(abspath $(RECORDING))
DECODE    = $(RECORDING_ABS).gnss-sdr

PACKAGES := gnuradio-dev libabsl-dev libarmadillo-dev libblas-dev liblapack-dev \
            libboost-dev libboost-chrono-dev libboost-date-time-dev \
            libboost-serialization-dev libboost-thread-dev libmatio-dev \
            libpugixml-dev libprotobuf-dev protobuf-compiler libssl-dev python3-mako \
            cmake g++ cpp make pkgconf

# dpkg-query, which tells the installed packages; empty on a computer
# without Debian's packaging, where check and deps refuse with NO_DPKG
# rather than count every package as missing.
DPKG_QUERY := $(shell command -v dpkg-query 2>/dev/null)
NO_DPKG := gnss-sdr: no dpkg-query on this computer: the packages are Ubuntu's, install them by hand (PACKAGES in tools/gnss-sdr/Makefile)

# Those of them that dpkg does not have installed, asked when a target uses
# the list. One status a line, one line an architecture: $(shell) makes the
# lines words, so a package installed for any architecture counts as there.
MISSING = $(strip $(foreach p,$(PACKAGES),$(if $(filter installed,\
            $(shell dpkg-query -W -f='$${Status}\n' $(p) 2>/dev/null)),,$(p))))

# The configuration: files alone. Front ends, FPGA and GPU blocks, tests,
# profilers and packaging off; nothing built from downloaded code
# (ENABLE_OWN_*); Abseil in place of glog and gflags, OpenSSL in place of
# GnuTLS; volk_gnsssdr finds the processor's features itself.
CMAKE_OPTIONS := \
	-DCMAKE_BUILD_TYPE=Release \
	-DPYTHON_EXECUTABLE=/usr/bin/python3 \
	-DENABLE_UHD=OFF \
	-DENABLE_OSMOSDR=OFF \
	-DENABLE_LIMESDR=OFF \
	-DENABLE_BLADERF=OFF \
	-DENABLE_POCKETSDR=OFF \
	-DENABLE_FMCOMMS2=OFF \
	-DENABLE_PLUTOSDR=OFF \
	-DENABLE_AD936X_SDR=OFF \
	-DENABLE_AD9361=OFF \
	-DENABLE_MAX2771=OFF \
	-DENABLE_DMA_PROXY=OFF \
	-DENABLE_RAW_UDP=OFF \
	-DENABLE_FLEXIBAND=OFF \
	-DENABLE_ARRAY=OFF \
	-DENABLE_ZMQ=OFF \
	-DENABLE_ION=OFF \
	-DENABLE_EVK1029=OFF \
	-DENABLE_FPGA=OFF \
	-DENABLE_OPENCL=OFF \
	-DENABLE_CUDA=OFF \
	-DENABLE_UNIT_TESTING=OFF \
	-DENABLE_UNIT_TESTING_MINIMAL=OFF \
	-DENABLE_UNIT_TESTING_EXTRA=OFF \
	-DENABLE_SYSTEM_TESTING=OFF \
	-DENABLE_SYSTEM_TESTING_EXTRA=OFF \
	-DENABLE_BENCHMARKS=OFF \
	-DENABLE_GNSS_SIM_INSTALL=OFF \
	-DENABLE_INSTALL_TESTS=OFF \
	-DENABLE_OWN_ABSEIL=OFF \
	-DENABLE_OWN_GLOG=OFF \
	-DENABLE_GLOG_AND_GFLAGS=OFF \
	-DENABLE_OWN_ARMADILLO=OFF \
	-DENABLE_OWN_GNSSTK=OFF \
	-DENABLE_CPUFEATURES=OFF \
	-DENABLE_ORC=OFF \
	-DENABLE_PROFILING=OFF \
	-DENABLE_GPERFTOOLS=OFF \
	-DENABLE_GPROF=OFF \
	-DENABLE_CLANG_TIDY=OFF \
	-DENABLE_PACKAGING=OFF \
	-DENABLE_GNUTLS=OFF \
	-DENABLE_ARMA_NO_DEBUG=ON

.PHONY: all check deps sources configure build install clean config decode

all: install

check:
	$(if $(DPKG_QUERY),,@echo "$(NO_DPKG)" >&2; exit 1)
	@missing="$(MISSING)"; \
	if [ -n "$$missing" ]; then \
		echo "missing Ubuntu packages: $$missing" >&2; \
		echo "install them with 'make gnss-sdr-deps', then run this again" >&2; \
		exit 1; \
	fi

# The missing packages installed by apt as root, for the person who runs it:
# sudo asks for their password. Nothing to do when every one is installed;
# without dpkg-query nothing is installed.
deps:
	$(if $(DPKG_QUERY),$(if $(MISSING),sudo apt install --no-install-recommends $(MISSING),@echo "gnss-sdr: every Ubuntu package it builds on is installed" >&2),@echo "$(NO_DPKG)" >&2; exit 1)

sources:
	$(call ZESDR_FETCH,$(GNSS_SDR_URL),$(GNSS_SDR_SHA256),$(TARBALL))

$(TARBALL): | sources

$(SRC)/CMakeLists.txt: $(TARBALL)
	mkdir -p $(OUT)
	tar -xzf $< -C $(OUT)
	touch $@

# Configured again when this Makefile (the options) changes; a library CMake
# would download instead of finding it fails the configuration. Googletest
# is announced whenever it is missing, but fetched only for the tests, which
# are off: the build's own check below proves nothing was fetched.
$(BUILD)/CMakeCache.txt: $(SRC)/CMakeLists.txt $(HERE)/Makefile | check
	cmake -S $(SRC) -B $(BUILD) $(CMAKE_OPTIONS) > $(OUT)/cmake.log 2>&1 || { tail -30 $(OUT)/cmake.log >&2; exit 1; }
	@if grep -i "will be downloaded" $(OUT)/cmake.log | grep -v -i googletest >&2; then \
		echo "CMake would download the above: install the missing packages" >&2; rm -f $@; exit 1; fi

configure: $(BUILD)/CMakeCache.txt

# The build's output in build.log; a download step in it fails the build.
build: configure
	$(MAKE) -C $(BUILD) -j$(JOBS) 2>&1 | tee $(OUT)/build.log
	@if grep "Performing download step" $(OUT)/build.log >&2; then \
		echo "the build downloaded the above" >&2; exit 1; fi

install: build
	install -m 755 $(BUILD)/install/gnss-sdr $(BUILD)/install/volk_gnsssdr_profile $(VENV)/bin/
	$(VENV)/bin/gnss-sdr --version

clean:
	rm -rf $(OUT) $(VENV)/bin/gnss-sdr $(VENV)/bin/volk_gnsssdr_profile

# Every name as one definition of its own: the preprocessor would put
# spaces into a name it joined from two.
config:
	@test -n "$(RECORDING)" || { echo "RECORDING=<prefix> of the recording's files (zesdr-play -p PREFIX)" >&2; exit 1; }
	@for n in 0 1 2; do test -f $(RECORDING_ABS)-$$n.sc16 || { echo "no $(RECORDING_ABS)-$$n.sc16" >&2; exit 1; }; done
	@test $$(stat -c %s $(RECORDING_ABS)-0.sc16) = $$(stat -c %s $(RECORDING_ABS)-2.sc16) && \
	 test $$(stat -c %s $(RECORDING_ABS)-1.sc16) = $$(stat -c %s $(RECORDING_ABS)-2.sc16) || \
		{ echo "the three files differ in length: record with zesdr-play's common_rate = true" >&2; exit 1; }
	@test ! -e $(DECODE)/gnss-sdr.log || \
		{ echo "$(DECODE) holds an earlier decode (gnss-sdr.log): move it aside first" >&2; exit 1; }
	mkdir -p $(DECODE)
	cpp -P -undef -nostdinc -x c \
		-DDMX_FILE0=$(RECORDING_ABS)-0.sc16 -DDMX_FILE1=$(RECORDING_ABS)-1.sc16 \
		-DDMX_FILE2=$(RECORDING_ABS)-2.sc16 -DDMX_OUTPUT=$(DECODE) \
		$(CONF) -o $(DECODE)/gnss-sdr.conf

decode: config
	cd $(DECODE) && nice -n $(NICE) $(VENV)/bin/gnss-sdr --config_file=gnss-sdr.conf 2>&1 | tee gnss-sdr.log
