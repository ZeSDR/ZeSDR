/*
 * shim.c: no-OS's platform functions, handed to the Chip's Bus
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
 * SPDX-License-Identifier: Apache-2.0
 *
 * The SPI and GPIO tables that the AD9361's init parameters name (chip.go):
 * each transfer and each level of a line goes to the Bus behind the
 * descriptor's handle, through the Go callbacks of callbacks.go. A line is
 * known by its number in the init parameters, the Go side's Line. The
 * delays sleep rather than spin: the driver waits for calibrations and
 * locks.
 */

#include <errno.h>
#include <stdint.h>
#include <time.h>

#include "no_os_alloc.h"
#include "no_os_delay.h"
#include "shim.h"
#include "_cgo_export.h"

/* The microseconds of a second and of a millisecond, the nanoseconds of
 * a microsecond and of a millisecond. */
#define SHIM_US_PER_S   1000000u
#define SHIM_MS_PER_S   1000u
#define SHIM_NS_PER_US  1000l
#define SHIM_NS_PER_MS  1000000l

/* The Bus's handle behind a descriptor's `extra`. */
static uintptr_t bus_of(void *extra)
{
	return *(const uintptr_t *)extra;
}

/* An SPI descriptor for the Bus that `param->extra` names. */
static int32_t spi_init(struct no_os_spi_desc **desc,
			const struct no_os_spi_init_param *param)
{
	struct no_os_spi_desc *d;

	if (!param->extra)
		return -EINVAL;
	d = no_os_calloc(1, sizeof(*d));
	if (!d)
		return -ENOMEM;
	d->device_id = param->device_id;
	d->extra = param->extra;
	*desc = d;
	return 0;
}

/* `data` sent, and replaced by what came back. */
static int32_t spi_write_and_read(struct no_os_spi_desc *desc,
				  uint8_t *data, uint16_t length)
{
	return zesdrBusTransfer(bus_of(desc->extra), data, length);
}

static int32_t spi_remove(struct no_os_spi_desc *desc)
{
	no_os_free(desc);
	return 0;
}

const struct no_os_spi_platform_ops shim_spi_ops = {
	.init = spi_init,
	.write_and_read = spi_write_and_read,
	.remove = spi_remove,
};

/* A descriptor of line `param->number` of the Bus that `param->extra`
 * names; the line is left as it is. */
static int32_t gpio_get(struct no_os_gpio_desc **desc,
			const struct no_os_gpio_init_param *param)
{
	struct no_os_gpio_desc *d;

	if (!param->extra || param->number < 0)
		return -EINVAL;
	d = no_os_calloc(1, sizeof(*d));
	if (!d)
		return -ENOMEM;
	d->number = param->number;
	d->extra = param->extra;
	*desc = d;
	return 0;
}

/* As gpio_get; no descriptor for a line numbered below 0. */
static int32_t gpio_get_optional(struct no_os_gpio_desc **desc,
				 const struct no_os_gpio_init_param *param)
{
	if (param->number < 0) {
		*desc = NULL;
		return 0;
	}
	return gpio_get(desc, param);
}

static int32_t gpio_remove(struct no_os_gpio_desc *desc)
{
	no_os_free(desc);
	return 0;
}

/* The line driven to `value`: an output's direction and its level are
 * one call of the Bus. */
static int32_t gpio_set_value(struct no_os_gpio_desc *desc, uint8_t value)
{
	return zesdrBusSetLine(bus_of(desc->extra), desc->number, value);
}

const struct no_os_gpio_platform_ops shim_gpio_ops = {
	.gpio_ops_get = gpio_get,
	.gpio_ops_get_optional = gpio_get_optional,
	.gpio_ops_remove = gpio_remove,
	.gpio_ops_direction_output = gpio_set_value,
	.gpio_ops_set_value = gpio_set_value,
};

/* `t` slept, through any signal. */
static void sleep_for(struct timespec t)
{
	while (nanosleep(&t, &t) < 0 && errno == EINTR)
		;
}

void no_os_udelay(uint32_t usecs)
{
	sleep_for((struct timespec){ usecs / SHIM_US_PER_S,
				     (long)(usecs % SHIM_US_PER_S) * SHIM_NS_PER_US });
}

void no_os_mdelay(uint32_t msecs)
{
	sleep_for((struct timespec){ msecs / SHIM_MS_PER_S,
				     (long)(msecs % SHIM_MS_PER_S) * SHIM_NS_PER_MS });
}
