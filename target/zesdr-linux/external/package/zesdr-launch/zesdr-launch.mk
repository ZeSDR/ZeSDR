#
# zesdr-launch.mk: builds zesdr-launch from its three source files with the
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

ZESDR_LAUNCH_VERSION = 1.0
ZESDR_LAUNCH_SITE = $(BR2_EXTERNAL_ZESDR_LINUX_PATH)/package/zesdr-launch/src
ZESDR_LAUNCH_SITE_METHOD = local
ZESDR_LAUNCH_LICENSE = Apache-2.0
ZESDR_LAUNCH_DEPENDENCIES = yajl

define ZESDR_LAUNCH_BUILD_CMDS
	$(TARGET_CC) $(TARGET_CFLAGS) $(TARGET_LDFLAGS) -std=gnu11 -Wall -Wextra -Werror \
		-o $(@D)/zesdr-launch $(@D)/zesdr-launch.c $(@D)/watch.c $(@D)/window.c -lyajl
endef

define ZESDR_LAUNCH_INSTALL_TARGET_CMDS
	$(INSTALL) -D -m 0755 $(@D)/zesdr-launch $(TARGET_DIR)/usr/sbin/zesdr-launch
endef

$(eval $(generic-package))
