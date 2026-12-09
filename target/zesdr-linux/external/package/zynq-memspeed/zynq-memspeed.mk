#
# zynq-memspeed.mk: builds memspeed from its one source file with the
# target's flags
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
# The source is in this tree (SITE_METHOD local); built with Buildroot's
# TARGET_CFLAGS, so with -Ofast and NEON like the rest of the target.

ZYNQ_MEMSPEED_VERSION = 1.0
ZYNQ_MEMSPEED_SITE = $(BR2_EXTERNAL_ZESDR_LINUX_PATH)/package/zynq-memspeed/src
ZYNQ_MEMSPEED_SITE_METHOD = local
ZYNQ_MEMSPEED_LICENSE = Apache-2.0

define ZYNQ_MEMSPEED_BUILD_CMDS
	$(TARGET_CC) $(TARGET_CFLAGS) $(TARGET_LDFLAGS) -std=gnu11 -Wall -Wextra -Werror \
		-o $(@D)/memspeed $(@D)/memspeed.c
endef

define ZYNQ_MEMSPEED_INSTALL_TARGET_CMDS
	$(INSTALL) -D -m 0755 $(@D)/memspeed $(TARGET_DIR)/usr/bin/memspeed
endef

$(eval $(generic-package))
