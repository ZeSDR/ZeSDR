//
// challenge.go: a key's login, the challenge bound to its connection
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

// A key's login (ARCH-105): the client signs with its Ed25519 key the
// text "zesdr.v1 login", a zero byte, the server's random 32-byte nonce for
// this connection, the SHA-256 of the server certificate it pinned and the
// agreed subprotocol (KeyLogin in the .proto). The signature cannot be
// replayed on another connection, nor relayed to the real board by a
// machine in the middle, which shows a certificate of its own. The
// server's side is here, and the message both sides sign and verify,
// Challenge: the client that signs is Python's.

package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"

	"zesdr-server/api"
)

// NonceSize is the size of the challenge's nonce, HelloReply.nonce.
const NonceSize = 32

// The texts in front of what a key signs, which keep a login's signature
// and a token's apart from each other and from anything else the same
// key signs (the .proto's KeyLogin and SignedToken).
const (
	loginContext = "zesdr.v1 login"
	tokenContext = "zesdr.v1 token"
)

// NewNonce returns a connection's challenge: 32 random bytes, new for every
// connection (HelloReply.nonce).
func NewNonce() [NonceSize]byte {
	var nonce [NonceSize]byte
	rand.Read(nonce[:])
	return nonce
}

// signed returns what a signature covers: the context's text, a zero byte,
// then the parts as they are.
func signed(context string, parts ...[]byte) []byte {
	message := append([]byte(context), 0)
	for _, part := range parts {
		message = append(message, part...)
	}
	return message
}

// Challenge returns what a key's login signs: the nonce of the
// connection's hello, the SHA-256 of the DER of the server certificate the
// client pinned, and the subprotocol as it was agreed ("zesdr.v1" or
// "zesdr.v1.json").
func Challenge(nonce [NonceSize]byte, certificate [sha256.Size]byte, subprotocol string) []byte {
	return signed(loginContext, nonce[:], certificate[:], []byte(subprotocol))
}

// KeyLogin takes a key's login on a connection: the key granted by its
// file (ARCH-104) and its signature over the Challenge of this
// connection's nonce, the server's certificate and the agreed subprotocol
// (ARCH-105). A refusal wraps ErrUnauthenticated and is logged.
func (s *Store) KeyLogin(login *api.KeyLogin, nonce [NonceSize]byte, certificate [sha256.Size]byte,
	subprotocol string) (Credential, error) {
	// The message's sizes, before anything is read by them.
	public, signature := login.GetPublicKey(), login.GetSignature()
	if len(public) != ed25519.PublicKeySize || len(signature) != ed25519.SignatureSize {
		return Credential{}, s.refused("key login", fmt.Errorf("a key of %d bytes, a signature of %d",
			len(public), len(signature)))
	}

	// The key's file, which holds the presented key: its name is its hash.
	fingerprint := Fingerprint(public)
	key, err := s.granted(s.paths.Keys, fingerprint)
	if err != nil {
		return Credential{}, err
	}

	// The signature over this connection's challenge.
	if !ed25519.Verify(key, Challenge(nonce, certificate, subprotocol), signature) {
		return Credential{}, s.refused("key login", errors.New("the signature does not hold"))
	}
	return Credential{Kind: api.Credential_CREDENTIAL_KEY, ID: fingerprint, store: s}, nil
}
