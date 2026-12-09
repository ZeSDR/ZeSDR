// SPDX-License-Identifier: GPL-2.0-only OR Apache-2.0
/*
 * zynq_boot_done.c: the boot declared done to zynq-boot, and its source shown
 *
 * Copyright (c) 2026 Milosch Meriac <meriac@bitqan.ae>
 *    developed at Bitqan Systems Design (bitqan.ae)
 *         From Idea to Manufacturable Product
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 * Alternatively, this file may be used under the terms of the GNU General
 * Public License, version 2 only: it is built with the kernel's headers,
 * which are under that licence, and the module is used under it.
 */

/*
 * Loading the module declares the boot done: it clears zynq-boot's flag
 * of a boot under way, bit 28 of slcr.REBOOT_STATUS, which the loader sets
 * at the hand-over. A reset with the flag still set starts the next boot
 * with the flash or the card at its safe clock (zynq-boot's DC-ARCH-BOOT-018,
 * -022;
 * REQ-BRD-010). It also reads the boot mode the BootROM latched at
 * power-on, slcr.BOOT_MODE[2:0], and shows it as its one parameter, boot,
 * read-only: qspi, sd, jtag or unknown (REQ-BRD-013), which the command
 * zesdr-boot prints. The SLCR is the kernel's syscon, unlocked by its early
 * set-up. Nothing else: no device; it stays loaded, and loading it again
 * changes nothing.
 */

#include <linux/bits.h>
#include <linux/err.h>
#include <linux/mfd/syscon.h>
#include <linux/module.h>
#include <linux/regmap.h>
#include <linux/string.h>

#define SLCR_REBOOT_STATUS  0x258
#define REBOOT_BOOTING      BIT(28)     /* zynq-boot's RESET_BOOTING. */
#define SLCR_BOOT_MODE      0x25C
#define BOOT_MODE_MASK      0x7         /* BOOT_MODE[2:0]; bit 3 is the PLLs' bypass. */
#define BOOT_MODE_JTAG      0
#define BOOT_MODE_QSPI      1
#define BOOT_MODE_SD        5
#define BOOT_SOURCE_SIZE    8           /* The longest word, "unknown", and its NUL. */

/* The boot source, as /sys/module/zynq_boot_done/parameters/boot shows it. */
static char boot[BOOT_SOURCE_SIZE] = "unknown";
module_param_string(boot, boot, sizeof(boot), 0444);
MODULE_PARM_DESC(boot, "the boot source the BootROM latched: qspi, sd, jtag or unknown");

/* The word for a boot mode. */
static const char *boot_source(unsigned int mode)
{
	switch (mode & BOOT_MODE_MASK) {
	case BOOT_MODE_QSPI:
		return "qspi";
	case BOOT_MODE_SD:
		return "sd";
	case BOOT_MODE_JTAG:
		return "jtag";
	default:
		return "unknown";
	}
}

static int __init zynq_boot_done_init(void)
{
	struct regmap *slcr = syscon_regmap_lookup_by_compatible("xlnx,zynq-slcr");
	unsigned int mode;
	int err;

	if (IS_ERR(slcr))
		return PTR_ERR(slcr);

	/* The boot declared done first; then its source, "unknown" if the
	 * mode cannot be read. */
	err = regmap_clear_bits(slcr, SLCR_REBOOT_STATUS, REBOOT_BOOTING);
	if (err)
		return err;
	if (!regmap_read(slcr, SLCR_BOOT_MODE, &mode))
		strscpy(boot, boot_source(mode), sizeof(boot));
	return 0;
}
module_init(zynq_boot_done_init);

MODULE_DESCRIPTION("The boot declared done to zynq-boot, and its source shown");
MODULE_LICENSE("GPL");
