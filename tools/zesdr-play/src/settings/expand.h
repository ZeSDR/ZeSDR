/*
 * expand.h: a string's ${NAME} from the environment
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
 * A string of the settings file may take a value from the environment, so
 * that no secret (a token) lives in the file: ${NAME} is the environment's
 * variable NAME, $$ a literal $. NAME is a letter or _, then letters,
 * digits and _. A variable that is not set, and a $ that begins neither,
 * are refused by name. Numbers and flags are not expanded: a key takes the
 * type it asks for (value.h).
 */

#ifndef __ZESDR_PLAY_SETTINGS_EXPAND_H__
#define __ZESDR_PLAY_SETTINGS_EXPAND_H__

#include <string>

namespace record {

// `text` with each ${NAME} replaced by the environment's NAME and each $$ by
// $. Throws std::invalid_argument, its message naming what is refused.
std::string expand(const std::string &text);

}  // namespace record

#endif /* __ZESDR_PLAY_SETTINGS_EXPAND_H__ */
