#!/bin/sh
#
# post-fakeroot.sh: the check of the root's accounts, once Buildroot has
# made them all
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
# Called by Buildroot inside fakeroot with the root's copy that its image is
# made from, after the accounts of the users' tables and of the packages are
# made in it. The build fails on an account that a password or an empty
# field opens (REQ-BRD-006).

set -eu
T=$1
fail() { echo "post-fakeroot.sh: $*" >&2; exit 1; }

# Every password field "*" or locked ("!..."): an empty one is the one that
# BusyBox's login lets in without asking.
[ -r "$T/etc/shadow" ] || fail "$T/etc/shadow cannot be read"
awk -F: '$2 != "*" && $2 !~ /^!/ { open = 1 } END { exit open }' "$T/etc/shadow" ||
    fail "an account with a password, or with an empty one (REQ-BRD-006)"
