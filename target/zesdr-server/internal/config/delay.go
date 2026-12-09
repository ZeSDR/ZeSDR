//
// delay.go: the delay that doubles with each failure in a row
//
// Copyright (c) 2026 Milosch Meriac <meriac@bitqan.ae>
//    developed at Bitqan Systems Design (bitqan.ae)
//         From Idea to Manufacturable Product
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0
//

// A delay that doubles with each failure in a row, up to a most, written
// once for the module: the web password's delay after a wrong password
// (internal/auth) and the clock's retry after a round that failed
// (internal/clock).

package config

import "time"

// Doubling returns the delay after the failures-th failure in a row: first
// after the first (and for a count below 1), doubled with each further
// failure, at most most.
func Doubling(first, most time.Duration, failures int) time.Duration {
	delay := first
	for i := 1; i < failures && delay < most; i++ {
		delay *= 2
	}
	return min(delay, most)
}
