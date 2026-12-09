//
// session.go: the clock's and the credentials' handlers, beside the worker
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

// The requests that make a credential on the board (ARCH-103, ARCH-104,
// ARCH-106, ARCH-109): token_mint, password_set and key_add, each of kind
// KIND_LOCAL, which the dispatcher serves on the Unix socket alone, and each
// answered by internal/auth's Store. internal/auth uses no package that knows
// the registry, so their handlers are registered here, and auth's errors are
// turned here into the reply's codes, as a handler answers with Fail's errors
// alone: an argument
// refused INVALID_ARGUMENT, a clock not synchronised FAILED_PRECONDITION, a
// refusal UNAUTHENTICATED, a password set while another hashes BUSY, one
// cancelled before its write CANCELLED; any other error, a file that cannot be
// written, INTERNAL. They run beside the radio's worker (ARCH-114), and so do
// the clock's two, which internal/clock's Register adds.

package main

import (
	"context"
	"errors"

	"zesdr-server/api"
	"zesdr-server/internal/auth"
	"zesdr-server/internal/clock"
	"zesdr-server/internal/control"
)

// authCodes are the reply's codes of auth's errors and of a request
// cancelled before its write, in the order they are tested.
var authCodes = []struct {
	err  error
	code api.Error_Code
}{
	{auth.ErrInvalid, api.Error_INVALID_ARGUMENT},
	{auth.ErrNotSynchronised, api.Error_FAILED_PRECONDITION},
	{auth.ErrUnauthenticated, api.Error_UNAUTHENTICATED},
	{auth.ErrBusy, api.Error_BUSY},
	{context.Canceled, api.Error_CANCELLED},
}

// registerSession adds to r the handlers that run beside the worker: the
// clock's, answered by clk, and those of the requests that make a
// credential, answered by store.
func registerSession(r *control.Registry, store *auth.Store, clk *clock.Clock) {
	// The clock's two.
	clock.Register(r, clk)

	// A token, signed by the board's own key.
	control.HandleBeside(r, func(_ *control.Call, req *api.ClientMessage_TokenMint) (*api.Response_TokenMint, error) {
		reply, err := store.Mint(req.TokenMint)
		if err != nil {
			return nil, authFailure(err)
		}
		return &api.Response_TokenMint{TokenMint: reply}, nil
	})

	// The web password, set anew.
	control.HandleBeside(r, func(call *control.Call, req *api.ClientMessage_PasswordSet) (*api.Response_PasswordSet, error) {
		if err := store.SetPassword(call.Context(), req.PasswordSet); err != nil {
			return nil, authFailure(err)
		}
		return &api.Response_PasswordSet{PasswordSet: &api.PasswordSetReply{}}, nil
	})

	// A client's key, granted as its file.
	control.HandleBeside(r, func(_ *control.Call, req *api.ClientMessage_KeyAdd) (*api.Response_KeyAdd, error) {
		reply, err := store.AddKey(req.KeyAdd)
		if err != nil {
			return nil, authFailure(err)
		}
		return &api.Response_KeyAdd{KeyAdd: reply}, nil
	})
}

// authFailure returns err as the reply's error: Fail's with the code of the
// auth error it wraps and its reason, or err itself, answered INTERNAL.
func authFailure(err error) error {
	for _, c := range authCodes {
		if errors.Is(err, c.err) {
			return control.Fail(c.code, 0, "%v", err)
		}
	}
	return err
}
