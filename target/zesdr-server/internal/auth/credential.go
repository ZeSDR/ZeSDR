//
// credential.go: how a connection logged in, and its files looked up again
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

// A Credential is how a connection logged in, and nothing of what it may
// do: there is one access level (ARCH-103). Its Check is called at every
// heartbeat (ARCH-107): a key's or a signer's file deleted or changed, or
// a web password set anew, ends the connection within one heartbeat
// (ARCH-104, ARCH-106, ARCH-109).

package auth

import (
	"crypto/ed25519"
	"crypto/sha256"
	"fmt"
	"time"

	"zesdr-server/api"
)

// Credential is how a connection logged in.
type Credential struct {
	// Kind is UNIX_SOCKET, KEY, TOKEN or PASSWORD.
	Kind api.Credential
	// ID is the key's fingerprint, the token's id in hex, "uid 1000" or
	// "password".
	ID string
	// Signer is a token's signer's fingerprint.
	Signer string
	// Expires is a token's expiry; zero otherwise.
	Expires time.Time

	// store is where Check looks the files up again.
	store *Store
	// password is the digest of the web password's file that admitted the
	// connection.
	password [sha256.Size]byte
}

// passwordID is the ID of every connection the web password admitted.
const passwordID = "password"

// UnixCredential returns the credential of a peer of the Unix socket, the
// socket file's group the kernel's check: uid is the peer's user, as its
// credentials (SO_PEERCRED) give it.
func UnixCredential(uid uint32) Credential {
	return Credential{Kind: api.Credential_CREDENTIAL_UNIX_SOCKET, ID: fmt.Sprintf("uid %d", uid)}
}

// Check looks the key's or the signer's file up again (ARCH-104, ARCH-106),
// or compares the web password's file with the one that admitted the
// connection (ARCH-109): at every heartbeat. It returns an error wrapping
// ErrUnauthenticated for a file gone or changed; the Unix socket's
// credential always holds.
func (c Credential) Check() error {
	switch c.Kind {
	case api.Credential_CREDENTIAL_UNIX_SOCKET:
		return nil
	case api.Credential_CREDENTIAL_KEY:
		_, err := c.store.granted(c.store.paths.Keys, c.ID)
		return err
	case api.Credential_CREDENTIAL_TOKEN:
		_, err := c.store.granted(c.store.paths.Signers, c.Signer)
		return err
	case api.Credential_CREDENTIAL_PASSWORD:
		_, digest, err := c.store.readPassword()
		if err == nil && digest != c.password {
			err = fmt.Errorf("%w: the web password was set anew", ErrUnauthenticated)
		}
		return err
	default:
		return fmt.Errorf("%w: no login", ErrUnauthenticated)
	}
}

// granted returns the key of dir's file named fingerprint, looked up as
// ARCH-104 says; a refusal is logged and wraps ErrUnauthenticated.
func (s *Store) granted(dir, fingerprint string) (ed25519.PublicKey, error) {
	key, err := lookupKey(dir, fingerprint, s.uid)
	if err != nil {
		return nil, s.refused("key file", err)
	}
	return key, nil
}
