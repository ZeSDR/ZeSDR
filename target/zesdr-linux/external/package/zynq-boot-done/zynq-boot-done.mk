#
# zynq-boot-done.mk: builds the module zynq_boot_done against the kernel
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

# The source is in this tree (SITE_METHOD local); built by the kernel's
# own build (kernel-module), installed into the root's modules, where
# modprobe finds it.

ZYNQ_BOOT_DONE_VERSION = 1.0
ZYNQ_BOOT_DONE_SITE = $(BR2_EXTERNAL_ZESDR_LINUX_PATH)/package/zynq-boot-done/src
ZYNQ_BOOT_DONE_SITE_METHOD = local
ZYNQ_BOOT_DONE_LICENSE = GPL-2.0-only OR Apache-2.0

$(eval $(kernel-module))
$(eval $(generic-package))
