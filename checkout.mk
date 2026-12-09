#
# checkout.mk: the main checkout of the tree that includes it, its cache of
# downloads and its version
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

# Included by the top Makefile and by those of target/zesdr-linux,
# tools/gnss-sdr and target/zesdr-server, so that each finds the one cache,
# whether make runs it from the top or by itself (make -C), in the main
# checkout or in one of its worktrees:
#
#   ZESDR_TREE      the tree this file is in: the main checkout or a
#                   worktree
#   ZESDR_CHECKOUT  the main checkout, the work tree of the common git
#                   directory of every worktree (git rev-parse
#                   --git-common-dir): the directory that holds it, when
#                   that directory is its .git; the one its core.worktree
#                   names, where it is kept apart (a submodule's, in its
#                   superproject's .git/modules); outside git, ZESDR_TREE
#   ZESDR_CACHE     every download, a directory per kind (linux,
#                   gnss-sdr, go-mod), in the main checkout's
#                   cache/, which git ignores: one for the checkout and all
#                   its worktrees, so that a download is fetched once and a
#                   worktree's removal takes none with it
#   ZESDR_VERSION   the tree's version: its tag (without the v) and the
#                   commits since, else the commit itself, -dirty with
#                   changes not committed; unknown outside git. The radio
#                   server's and Linux's root's, one for every board
#
# None is exported, so that no recipe's commands see them: a make below
# includes this file and works them out again, and a value given on the
# command line reaches it through MAKEFLAGS.
ZESDR_TREE     := $(realpath $(dir $(lastword $(MAKEFILE_LIST))))
ZESDR_GIT      := $(shell git -C $(ZESDR_TREE) rev-parse --path-format=absolute --git-common-dir 2>/dev/null)
ZESDR_APART    := $(if $(filter-out %/.git,$(ZESDR_GIT)),$(shell git --git-dir=$(ZESDR_GIT) config core.worktree \
                    >/dev/null && git --git-dir=$(ZESDR_GIT) rev-parse --show-toplevel 2>/dev/null))
ZESDR_CHECKOUT := $(or $(patsubst %/.git,%,$(filter %/.git,$(ZESDR_GIT))),$(ZESDR_APART),$(ZESDR_TREE))
ZESDR_CACHE    := $(ZESDR_CHECKOUT)/cache
ZESDR_VERSION  := $(or $(shell git -C $(ZESDR_TREE) describe --tags --always --abbrev=4 --dirty \
                    2>/dev/null | sed s/^v//),unknown)

# $(call ZESDR_FETCH,URL,SHA256,FILE): a recipe's lines that fetch URL into
# FILE with curl, through a part file beside it that is moved into place
# only when its SHA-256 is SHA256; a FILE already there that matches is
# kept, and one that does not is replaced.
define ZESDR_FETCH
	@mkdir -p $(dir $(3))
	@echo "$(2)  $(3)" | sha256sum -c --quiet - 2>/dev/null || { \
	    curl -fL --retry 3 -o $(3).part $(1) && echo "$(2)  $(3).part" | sha256sum -c --quiet - && \
	    mv $(3).part $(3); } || { rm -f $(3).part; echo "$(1): no file with SHA-256 $(2)" >&2; exit 1; }
endef
