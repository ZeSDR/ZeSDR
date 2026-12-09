/*
 * app_config.h: no-OS's configuration of the AD9361 driver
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
 * Every no-OS project provides an app_config.h; the AD9361 driver includes
 * it. This one selects the AD9361 (not the AD9364 or AD9363), the split gain
 * table and the driver's messages, which the no-OS wrappers (noos.h) send to
 * standard error. AXI_ADC_NOT_PRESENT, which removes the driver's use of
 * ADI's FPGA cores, is a cgo flag of the package (chip.go), so that every
 * file sees it, those that read the driver's headers before this one too.
 */

#ifndef __ZESDR_SERVER_INTERNAL_RADIO_CHIP_APP_CONFIG_H__
#define __ZESDR_SERVER_INTERNAL_RADIO_CHIP_APP_CONFIG_H__

#define HAVE_SPLIT_GAIN_TABLE   1   /* The split gain table's code is built. */

#define AD9361_DEVICE           1   /* The AD9361. */
#define AD9364_DEVICE           0
#define AD9363A_DEVICE          0

#ifndef AXI_ADC_NOT_PRESENT
#error "AXI_ADC_NOT_PRESENT must be a cgo flag of the package (chip.go)"
#endif

#define HAVE_VERBOSE_MESSAGES       /* The driver's errors and warnings. */

#endif
