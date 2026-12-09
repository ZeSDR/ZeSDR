#
# Makefile: zesdr-play, which records ZeSDR's streams and plays files, in C++17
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

# Run from the project root as make zesdr-play (or make -C
# tools/zesdr-play). Built into build/zesdr-play (OUT=), for this
# computer's processor (-march=native: its SIMD units), and copied into the
# environment's bin ($(VENV)/bin). OUT is
# a prefix as the environment is: the tool in OUT/bin, and the shipped
# bands, which it reads from its directory's parent (ARCH-120), and the GNSS
# settings linked into OUT/share/zesdr, so that the build runs as it is
# (the environment's are the top Makefile's links).
#
# Targets: all (the default: the build and its copy), build, clean.
#
# The packets' fields, and the spectra's record (format.py beside this
# Makefile), come from the C headers that the formats' generator of the
# gateware release in GATEWARE_DIR (the project's Makefile names
# build/<board>/gateware, which make gateware unpacks) writes from the
# descriptions, the release's and this tool's own, into $(OUT)/generated
# before the first source is compiled; it leaves a header whose text would
# not change untouched, so that nothing is compiled again for it. The same
# generator writes zesdr_constants.h there, the constants the recorder
# shares with the radio server's clients (the network checks' figures, the
# heartbeat, the messages' sizes, the address's variable and default, the
# slots and their ports, the band plan's numbers).
# PYTHON runs the generator (Python's standard library alone).
#
# The radio server's messages, in C++, are protoc's from the protocol's
# one description, target/zesdr-server/api/zesdr.proto (ARCH-098), into
# $(OUT)/generated/pb, never committed: compiled with the tool, protoc's
# own code held to its own warnings, not the tool's. The client links the
# system's OpenSSL (TLS 1.3, SHA-256, Ed25519) and Protobuf; Boost's Beast
# and Asio, and its JSON and Endian, which read a recording's description
# and a WAV file's header to play them, are header-only. The three system
# packages: libssl-dev, libboost-dev, libprotobuf-dev with protobuf-compiler
# (make depend).

HERE     := $(abspath $(dir $(lastword $(MAKEFILE_LIST))))
TOMLPP   := $(HERE)/3rdparty/tomlplusplus/include
ROOT     := $(abspath $(HERE)/../..)
VENV     ?= $(ROOT)/.venv
OUT      ?= $(ROOT)/build/zesdr-play
CXX      ?= g++
PYTHON   ?= python3
PROTOC   ?= protoc
CXXFLAGS ?= -std=c++17 -Ofast -march=native -Wall -Wextra -Werror -pthread -MMD -MP
CFLAGS   ?= -std=gnu11 -O2 -march=native -Wall -Wextra -Werror -MMD -MP
LDFLAGS  ?= -pthread
LDLIBS   ?= -lprotobuf -lssl -lcrypto

GENERATED    := $(OUT)/generated
PROTO        := $(ROOT)/target/zesdr-server/api/zesdr.proto
PB           := $(GENERATED)/pb
# The generator, the release's descriptions beside it, and this tool's own
# stored format, which the generator takes from the tools' directory
# (--tools).
GATEWARE_DIR ?=
GENERATOR    := $(GATEWARE_DIR)/python
FORMATS      := $(PYTHON) $(GENERATOR)/formats.py --tools $(ROOT)/tools
DESCRIPTIONS := $(GENERATOR)/formats.py $(shell find $(GENERATOR)/bitqan -name '*.py' 2>/dev/null) \
                $(HERE)/format.py

# The C++ sources, in src and its directories by domain at any depth, and
# the plain C one, the receive ring (net/udp_ring.c). A source includes the
# project's headers by their path below src, toml++'s by <toml++/toml.hpp> from
# its submodule (3rdparty, as a system header, so that its own warnings do not
# stop the build); each object lands in OUT under the same path.
SOURCES  := $(sort $(shell find $(HERE)/src -name '*.cc'))
C_SOURCES := $(sort $(shell find $(HERE)/src -name '*.c'))
OBJECTS  := $(patsubst $(HERE)/src/%.cc,$(OUT)/%.o,$(SOURCES)) $(patsubst $(HERE)/src/%.c,$(OUT)/%.o,$(C_SOURCES)) \
            $(PB)/zesdr.pb.o
PROGRAM  := $(OUT)/bin/zesdr-play
SHARE    := $(addprefix $(OUT)/share/zesdr/,bands.toml spectrumengine-gnss.toml downmixer-gnss-l1.toml)

.PHONY: all build clean toml

all: build
	install -m 755 $(PROGRAM) $(VENV)/bin/

build: $(PROGRAM) $(SHARE)

$(PROGRAM): $(OBJECTS)
	mkdir -p $(@D)
	$(CXX) $(LDFLAGS) -o $@ $^ $(LDLIBS)

$(SHARE): $(OUT)/share/zesdr/%: $(ROOT)/host/share/%
	mkdir -p $(@D)
	ln -sf $< $@

$(OUT)/%.o: $(HERE)/src/%.cc | $(GENERATED)/.made toml
	mkdir -p $(@D)
	$(CXX) $(CXXFLAGS) -I$(HERE)/src -I$(GENERATED) -I$(PB) -isystem $(TOMLPP) -c -o $@ $<

# protoc's messages, compiled without -Werror: its code is held to its own
# warnings, not the tool's.
$(PB)/zesdr.pb.o: $(GENERATED)/.made
	$(CXX) $(filter-out -Werror,$(CXXFLAGS)) -isystem $(PB) -c -o $@ $(PB)/zesdr.pb.cc

# The settings file's values, the bands' and the band plan's ranges and a
# recording's description's numbers are checked to be finite, which -Ofast's
# -ffast-math lets the compiler assume they are; the band plan rounds half
# to even as Python does: these sources are compiled without it.
$(OUT)/settings/%.o: CXXFLAGS += -fno-fast-math
$(OUT)/server/radio/band_plan.o: CXXFLAGS += -fno-fast-math
$(OUT)/server/radio/bands.o: CXXFLAGS += -fno-fast-math
$(OUT)/play/file/%.o: CXXFLAGS += -fno-fast-math

$(OUT)/%.o: $(HERE)/src/%.c
	mkdir -p $(@D)
	$(CC) $(CFLAGS) -c -o $@ $<

# The generated headers, written anew when a description or the generator
# changes, and the messages anew when the .proto changes; the stamp records
# when. A source is compiled again for a header whose text changed (its
# dependencies, -MMD), and for no other.
$(GENERATED)/.made: $(DESCRIPTIONS) $(PROTO) $(HERE)/Makefile
	@test -f "$(GENERATOR)/formats.py" || \
	    { echo "no gateware release in GATEWARE_DIR ('$(GATEWARE_DIR)'): run make zesdr-play in the project's root" >&2; exit 1; }
	$(FORMATS) c $(GENERATED)
	$(FORMATS) constants c $(GENERATED)/zesdr_constants.h
	mkdir -p $(PB)
	$(PROTOC) -I $(dir $(PROTO)) --cpp_out=$(PB) $(notdir $(PROTO))
	touch $@

$(GENERATED)/%.h: $(GENERATED)/.made ;

# toml++'s checkout, which the settings' sources need.
toml:
	@test -f $(TOMLPP)/toml++/toml.hpp || \
	    { echo "no toml++ in $(TOMLPP): git submodule update --init" >&2; exit 1; }

clean:
	$(RM) -r $(OUT) $(VENV)/bin/zesdr-play

-include $(OBJECTS:.o=.d)
