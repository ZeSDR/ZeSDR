#
# fw-update.mk: builds fw_update from its one source file with the
# target's compiler and flags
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

FW_UPDATE_VERSION = 1.0
FW_UPDATE_SITE = $(BR2_EXTERNAL_ZESDR_LINUX_PATH)/package/fw-update/src
FW_UPDATE_SITE_METHOD = local
FW_UPDATE_LICENSE = Apache-2.0

define FW_UPDATE_BUILD_CMDS
	$(TARGET_CC) $(TARGET_CFLAGS) $(TARGET_LDFLAGS) -std=gnu11 -Wall -Wextra -Werror \
		-o $(@D)/fw_update $(@D)/fw_update.c
endef

define FW_UPDATE_INSTALL_TARGET_CMDS
	$(INSTALL) -D -m 0755 $(@D)/fw_update $(TARGET_DIR)/usr/sbin/fw_update
endef

$(eval $(generic-package))
