//
// failure.go: the radio's errors as the replies' codes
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

// The radio's packages return Go errors: the driver's (an errno wrapped
// with its call), chip.ErrNotInitialized, a context's, an argument wrapped
// with EINVAL. Failure turns each into the reply's error, its code and its
// errno (the .proto's Error), so that the handlers of every radio package
// answer alike.

package port

import (
	"context"
	"errors"
	"fmt"
	"syscall"

	"zesdr-server/api"
	"zesdr-server/internal/control"
	"zesdr-server/internal/radio/chip"
)

// Invalid returns an INVALID_ARGUMENT failure (-22) with its reason, for
// a request's words out of their ranges.
func Invalid(format string, args ...any) error {
	return control.Fail(api.Error_INVALID_ARGUMENT, syscall.EINVAL, "%s", fmt.Sprintf(format, args...))
}

// Failure returns err as a handler's error: err itself where it is one
// already (control.Fail's); CANCELLED for a context that ended;
// FAILED_PRECONDITION (-107) without the driver; INVALID_ARGUMENT for
// EINVAL; DEVICE_ERROR with the errno err carries (-5 for none), for the
// rest. nil for nil.
func Failure(err error) error {
	var errno syscall.Errno
	switch {
	case err == nil:
		return nil
	case control.IsFailure(err):
		return err
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return control.Fail(api.Error_CANCELLED, syscall.ECANCELED, "cancelled: %v", err)
	case errors.Is(err, chip.ErrNotInitialized):
		return control.Fail(api.Error_FAILED_PRECONDITION, syscall.ENOTCONN, "no driver: init first")
	case errors.Is(err, syscall.EINVAL):
		return control.Fail(api.Error_INVALID_ARGUMENT, syscall.EINVAL, "%v", err)
	case errors.As(err, &errno):
		return control.Fail(api.Error_DEVICE_ERROR, errno, "%v", err)
	}
	return control.Fail(api.Error_DEVICE_ERROR, syscall.EIO, "%v", err)
}
