#
# boards.mk: the boards, from Linux's external tree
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

# Included by the top Makefile and by Linux's, so that both take one list,
# whether make runs Linux's from the top or by itself (make -C):
#
#   ZESDR_BOARDS    the boards: each a directory of the external tree beside
#                   this file but common, named with an underscore for the
#                   dash (antsdr_e200), as the gateware names them
#                   (ARCH-125)
ZESDR_BOARDS := $(subst -,_,$(filter-out common,$(notdir \
                $(wildcard $(dir $(lastword $(MAKEFILE_LIST)))external/board/*))))
