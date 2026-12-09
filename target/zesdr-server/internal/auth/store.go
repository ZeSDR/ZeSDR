//
// store.go: the server's credentials, on the card and in the board's store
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

// The Store is the server's one view of its credentials' files: the
// directories of keys and signers on the card, each made by its first file,
// within a credential call's window, as the card is read-only at every
// other instant (ARCH-134), and a key added from the Unix socket (key add,
// of kind KIND_LOCAL, ARCH-103). It
// keeps no copy of a key or a signer: every login and every heartbeat
// reads the one file it names (ARCH-104).

package auth

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"zesdr-server/api"
	"zesdr-server/internal/config"
)

// The errors a caller tells apart, each wrapped with its reason.
var (
	// ErrUnauthenticated: a login refused, or a credential gone.
	ErrUnauthenticated = errors.New("not authenticated")
	// ErrNotSynchronised: the clock is not synchronised (ARCH-106).
	ErrNotSynchronised = errors.New("the clock is not synchronised")
	// ErrInvalid: a request's argument out of its range or of the wrong
	// form.
	ErrInvalid = errors.New("invalid argument")
	// ErrNotProvisioned: the card holds no web password (ARCH-109).
	ErrNotProvisioned = errors.New("no web password on the card")
	// ErrBusy: another password set is hashing.
	ErrBusy = errors.New("another password set is under way")
)

// Clock is the time that tokens are minted and checked by (ARCH-106,
// ARCH-112).
type Clock interface {
	// Now returns the synchronised time, the last synchronised instant
	// carried on by the monotonic clock, and whether the clock is
	// synchronised now.
	Now() (time.Time, bool)
}

// Store is the server's credentials, on the card and in the board's store
// (ARCH-111).
type Store struct {
	paths config.Paths
	clock Clock
	// uid is the server's user, whose files are taken beside root's.
	uid uint32
	// signing is held while the board's signing key is read or made.
	signing sync.Mutex
	// password is the web password's state in memory.
	password *passwordState
	// refusals bounds the log of the refusals.
	refusals refusalLog
}

// NewStore returns the credentials in paths, minted and checked by clock;
// its web password's in-memory hash is keyed afresh (ARCH-109).
func NewStore(paths config.Paths, clock Clock) *Store {
	return &Store{paths: paths, clock: clock, uid: uint32(os.Getuid()), password: newPasswordState()}
}

// AddKey grants a key: its OpenSSH line written as keys/<fingerprint>
// (key add, ARCH-104). A line that is not one Ed25519 key is refused with
// ErrInvalid, and nothing is written.
func (s *Store) AddKey(req *api.KeyAddRequest) (*api.KeyAddReply, error) {
	// One line of one Ed25519 key.
	line := strings.TrimSpace(req.GetKey())
	if len(line) >= keyFileSize {
		return nil, fmt.Errorf("%w: a key line longer than %d bytes", ErrInvalid, keyFileSize-1)
	}
	key, err := parseKeyLine([]byte(line))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}

	// Its file, named by its fingerprint, in keys/, made with it.
	fingerprint := Fingerprint(key)
	path := filepath.Join(s.paths.Keys, fingerprint)
	if err := s.paths.Mkdir(s.paths.Keys, dirMode); err != nil {
		return nil, err
	}
	if err := s.paths.WriteFile(path, []byte(line+"\n"), publicMode); err != nil {
		return nil, err
	}
	slog.Info("auth: key added", "fingerprint", fingerprint)
	return &api.KeyAddReply{Fingerprint: fingerprint, Path: path}, nil
}
