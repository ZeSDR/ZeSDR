#
# external.mk: the external tree's packages, and the C library kept to
# exact IEEE floating point under -Ofast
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
# The whole target is built with -Ofast (BR2_OPTIMIZE_FAST, REQ-DEV-001):
# with it GCC vectorizes floating point onto NEON, which it does not under
# IEEE rules (NEON flushes denormals to zero). musl is the one exception:
# its libm depends on exact rounding (tricks such as x + 0x1.8p52 - 0x1.8p52
# that -ffast-math folds away), so it gets -fno-fast-math after Buildroot's
# flags; it is still built at -O3 level for the rest.

MUSL_EXTRA_CFLAGS += -fno-fast-math

include $(sort $(wildcard $(BR2_EXTERNAL_ZESDR_LINUX_PATH)/package/*/*.mk))
