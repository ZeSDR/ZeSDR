/*
 * shim.h: the platform shim between no-OS and Go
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
 * no-OS reaches the hardware through two tables of functions, SPI and GPIO,
 * and two delays (ARCH-097). The tables here hand every transfer and every
 * line's level to the package's Go side (callbacks.go), which passes it to
 * the chip's Bus: the board's devices (board.c) or the offline tests'
 * stand-in. The `extra` of both init parameters points to the Bus's handle,
 * a uintptr_t in C's memory that the Chip owns. All functions return 0, a
 * file descriptor or a negative errno.
 */

#ifndef __ZESDR_SERVER_INTERNAL_RADIO_CHIP_SHIM_H__
#define __ZESDR_SERVER_INTERNAL_RADIO_CHIP_SHIM_H__

#include <stdint.h>

#include "no_os_gpio.h"
#include "no_os_spi.h"

/* no-OS's tables, which forward to the Chip's Bus. */
extern const struct no_os_spi_platform_ops shim_spi_ops;
extern const struct no_os_gpio_platform_ops shim_gpio_ops;

/* The board's SPI device at `path` opened in the AD9361's mode, 8-bit
 * words, at most `hz`: its descriptor. */
int shim_spi_open(const char *path, uint32_t hz);

/* One full-duplex transfer of `length` bytes on the SPI device `fd`, the
 * chip select held for its length. */
int shim_spi_transfer(int fd, const uint8_t *tx, uint8_t *rx, uint32_t length, uint32_t hz);

/* The line named `name` of the GPIO chip at `path` requested as an output
 * driven low, for `consumer`: the line's descriptor; -ENOENT when the chip
 * has no such line. */
int shim_gpio_request_low(const char *path, const char *name, const char *consumer);

/* The requested line `fd` driven high or low. */
int shim_gpio_set(int fd, int high);

#endif
