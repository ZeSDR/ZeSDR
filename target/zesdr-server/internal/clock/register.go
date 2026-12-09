//
// register.go: the clock's requests, beside the radio's worker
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

// The clock's two requests (ARCH-112), registered beside the radio's
// worker, as they touch no radio state and a round waits for the time
// servers for up to 15 s each (ARCH-114): time_get the state as it stands,
// clock_reset the floor cleared and the state after a round. No request
// forces a round otherwise: the clock keeps its own schedule. A
// clock_reset cancelled while it waits for its round is answered
// CANCELLED, its floor cleared all the same, as the operator asked. A
// floor that cannot be removed is INTERNAL.

package clock

import (
	"context"
	"errors"

	"zesdr-server/api"
	"zesdr-server/internal/control"
)

// Register adds the clock's handlers to r, each answered by c.
func Register(r *control.Registry, c *Clock) {
	// The state as it stands.
	control.HandleBeside(r, func(*control.Call, *api.ClientMessage_TimeGet) (*api.Response_TimeGet, error) {
		return &api.Response_TimeGet{TimeGet: c.Reply()}, nil
	})

	// The floor cleared, then a round, and its state.
	control.HandleBeside(r, func(call *control.Call, _ *api.ClientMessage_ClockReset) (*api.Response_ClockReset, error) {
		reply, err := c.Reset(call.Context())
		if err != nil {
			return nil, cancelled(err)
		}
		return &api.Response_ClockReset{ClockReset: reply}, nil
	})
}

// cancelled returns err as the reply's error: CANCELLED for a request's
// context that ended, else err itself, answered INTERNAL.
func cancelled(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return control.Fail(api.Error_CANCELLED, 0, "cancelled while waiting for the time servers")
	}
	return err
}
