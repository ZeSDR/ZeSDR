/*
 * noos.h: the setting under which no-OS's sources are compiled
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
 * Each noos_*.c file of the package compiles one source file of no-OS, as it
 * is (ARCH-097), behind this header. The driver prints its messages with
 * printf; they go to standard error, so that standard output carries what
 * the program says and nothing of the driver's.
 */

#ifndef __ZESDR_SERVER_INTERNAL_RADIO_CHIP_NOOS_H__
#define __ZESDR_SERVER_INTERNAL_RADIO_CHIP_NOOS_H__

#include <stdio.h>

#define printf(...) fprintf(stderr, __VA_ARGS__)

#endif
