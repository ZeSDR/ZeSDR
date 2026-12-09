//
// doc.go: the package documentation of the board's clock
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

// Package clock keeps the board's clock (ARCH-112, REQ-NET-012): an SNTP
// client, github.com/beevik/ntp, which listens on no port, asks the time
// servers config gives it (ZESDR_NTP: the card's config.json's, else DHCP's,
// else pool.ntp.org), at the start until it is synchronised, then every
// Interval and at an operator's clock_reset, no other request forcing a round;
// it sets the system clock through CAP_SYS_TIME, which the container grants
// (ARCH-111), and says whether the clock is synchronised, for the tokens
// (ARCH-106). Its guard keeps a floor, the highest synchronised time reached,
// saved in memory in /run/zesdr, refuses a reply an hour below it, and takes
// a jump of more than an hour forward only when replies agree on it over ten
// minutes; without a floor, as at every boot, it takes every reply.
//
// Its interface: New makes the server's one Clock; Run is its goroutine; Now
// is the synchronised time that internal/auth's tokens are minted and checked
// by (auth.Clock); Reply and Reset answer time_get and clock_reset
// (TimeReply), Reset clearing the floor and asking for a round, the one
// request that does, and Register adds their handlers to control's registry,
// beside the radio's worker (ARCH-114); the function given to New receives a
// ClockEvent at every gain and loss of the synchronisation.
//
// Its one goroutine, Run's, makes the queries and keeps their timer. It
// uses config and control of the module, and api.
package clock
