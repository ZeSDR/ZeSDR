/*
 * board.c: the board's SPI device and GPIO chip, for the Board's Bus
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
 * The AD9361's SPI port is spidev, its RESETB a line of the PS's GPIO chip,
 * requested through the character device's uAPI v2 and found by its name in
 * the device tree's gpio-line-names (ARCH-113). A requested line is held
 * while its descriptor lives; released, it keeps its level, as the PS's GPIO
 * controller does not change it.
 */

#include <errno.h>
#include <fcntl.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <sys/ioctl.h>
#include <unistd.h>

#include <linux/gpio.h>
#include <linux/spi/spidev.h>

#include "shim.h"

/* The AD9361's SPI words: bytes. */
#define BOARD_SPI_BITS 8

int shim_spi_open(const char *path, uint32_t hz)
{
	uint8_t mode = SPI_MODE_1, bits = BOARD_SPI_BITS;
	int fd, code;

	/* The device, then its mode, word size and clock. */
	fd = open(path, O_RDWR | O_CLOEXEC);
	if (fd < 0)
		return -errno;
	if (ioctl(fd, SPI_IOC_WR_MODE, &mode) < 0 ||
	    ioctl(fd, SPI_IOC_WR_BITS_PER_WORD, &bits) < 0 ||
	    ioctl(fd, SPI_IOC_WR_MAX_SPEED_HZ, &hz) < 0) {
		code = -errno;
		close(fd);
		return code;
	}
	return fd;
}

int shim_spi_transfer(int fd, const uint8_t *tx, uint8_t *rx, uint32_t length, uint32_t hz)
{
	struct spi_ioc_transfer t;

	memset(&t, 0, sizeof(t));
	t.tx_buf = (uintptr_t)tx;
	t.rx_buf = (uintptr_t)rx;
	t.len = length;
	t.speed_hz = hz;
	t.bits_per_word = BOARD_SPI_BITS;
	if (ioctl(fd, SPI_IOC_MESSAGE(1), &t) < 0)
		return -errno;
	return 0;
}

/* The number of the line `name` of the GPIO chip `chip`, or -ENOENT. */
static int line_by_name(int chip, const char *name)
{
	struct gpiochip_info info;
	unsigned int i;

	if (ioctl(chip, GPIO_GET_CHIPINFO_IOCTL, &info) < 0)
		return -errno;
	for (i = 0; i < info.lines; i++) {
		struct gpio_v2_line_info line = { .offset = i };

		if (!ioctl(chip, GPIO_V2_GET_LINEINFO_IOCTL, &line) && !strcmp(line.name, name))
			return (int)i;
	}
	return -ENOENT;
}

int shim_gpio_request_low(const char *path, const char *name, const char *consumer)
{
	struct gpio_v2_line_request request;
	int chip, line, code = 0;

	/* The chip, and the line by its name. */
	chip = open(path, O_RDWR | O_CLOEXEC);
	if (chip < 0)
		return -errno;
	line = line_by_name(chip, name);
	if (line < 0) {
		close(chip);
		return line;
	}

	/* The line requested as an output, configured low with it. */
	memset(&request, 0, sizeof(request));
	request.offsets[0] = (uint32_t)line;
	request.num_lines = 1;
	request.config.flags = GPIO_V2_LINE_FLAG_OUTPUT;
	request.config.num_attrs = 1;
	request.config.attrs[0].attr.id = GPIO_V2_LINE_ATTR_ID_OUTPUT_VALUES;
	request.config.attrs[0].attr.values = 0;
	request.config.attrs[0].mask = 1;
	snprintf(request.consumer, sizeof(request.consumer), "%s", consumer);
	if (ioctl(chip, GPIO_V2_GET_LINE_IOCTL, &request) < 0)
		code = -errno;
	close(chip);
	return code ? code : request.fd;
}

int shim_gpio_set(int fd, int high)
{
	struct gpio_v2_line_values values = { .bits = high ? 1 : 0, .mask = 1 };

	if (ioctl(fd, GPIO_V2_LINE_SET_VALUES_IOCTL, &values) < 0)
		return -errno;
	return 0;
}
