//
// token.go: the board's signing key, tokens minted and tokens taken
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

// A token (ARCH-106) is the .proto's Token (its expiry, its minting
// instant, a random 16-byte id, its signer's fingerprint), signed whole
// with Ed25519 in a SignedToken and carried as base64url text without
// padding. It is minted with the board's own key, and taken only while the
// clock is synchronised, its signer's file holds, its signature holds, its
// minting instant is not ahead of the clock and its expiry is behind it. It
// lives at most 90 days. The server keeps no
// list of tokens.

package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"time"

	"google.golang.org/protobuf/proto"

	"zesdr-server/api"
)

// A token's lifetime, from its minting: at least a minute, at most 90 days
// (TokenMintRequest.lifetime_s).
const (
	TokenLifetimeMin = time.Minute
	TokenLifetimeMax = 90 * 24 * time.Hour
)

// The token's id, and the longest text taken: a token is about 230
// characters, and a login before it is at most 4 KiB (ARCH-114).
const (
	tokenIDSize   = 16
	tokenTextSize = 1 << 10
)

// pemPrivateKey is the PEM type of a PKCS #8 private key, as the signing
// key and the certificate's key are written.
const pemPrivateKey = "PRIVATE KEY"

// signer returns the board's signing key and its fingerprint, made where it
// is missing: a key pair new at the first mint, and new again when the
// board's own signer file is gone, so that deleting that file revokes
// every token it signed and rotates the key (ARCH-106). The private half
// goes into the board's store, the public half into signers/ on the card,
// within the mint's window (ARCH-134, ARCH-135). A file that exists but
// fails its checks is an error: nothing is made over it. A mint outside a
// window, which the wrapper never makes, writes a new key to the store and
// fails on the card, and the next mint makes a key again: a key made for
// nothing, and no token taken that should not be.
func (s *Store) signer() (ed25519.PrivateKey, string, error) {
	s.signing.Lock()
	defer s.signing.Unlock()

	// The key and its signer file, as they are.
	key, err := s.readSigningKey()
	if err == nil {
		fingerprint := Fingerprint(key.Public().(ed25519.PublicKey))
		_, err = lookupKey(s.paths.Signers, fingerprint, s.uid)
		if err == nil {
			return key, fingerprint, nil
		}
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, "", err
	}

	// Either missing: a new pair, the private half first, so that a key
	// without its signer file is made again at the next mint; signers/
	// made with its first file.
	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, "", err
	}
	if err := s.paths.WriteFile(s.paths.SigningKey, pem.EncodeToMemory(&pem.Block{Type: pemPrivateKey, Bytes: der}),
		secretMode); err != nil {
		return nil, "", err
	}
	fingerprint := Fingerprint(public)
	if err := s.paths.Mkdir(s.paths.Signers, dirMode); err != nil {
		return nil, "", err
	}
	if err := s.paths.WriteFile(filepath.Join(s.paths.Signers, fingerprint), KeyLine(public), publicMode); err != nil {
		return nil, "", err
	}
	slog.Info("auth: the board's signing key made", "signer", fingerprint)
	return key, fingerprint, nil
}

// readSigningKey returns the board's signing key from its file, read with
// the checks of every credential's file.
func (s *Store) readSigningKey() (ed25519.PrivateKey, error) {
	// The file, and its one PEM block.
	data, err := readChecked(s.paths.SigningKey, s.uid, stateFileSize)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != pemPrivateKey {
		return nil, fmt.Errorf("%s: no %s", s.paths.SigningKey, pemPrivateKey)
	}

	// Its key, an Ed25519 one.
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.paths.SigningKey, err)
	}
	key, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("%s: no Ed25519 key", s.paths.SigningKey)
	}
	return key, nil
}

// Mint returns a token of the asked lifetime, signed by the board's own key
// (token mint, of kind KIND_LOCAL, ARCH-103). A lifetime out of its range is
// refused with ErrInvalid, a mint while the clock is not synchronised with
// ErrNotSynchronised (ARCH-106).
func (s *Store) Mint(req *api.TokenMintRequest) (*api.TokenMintReply, error) {
	// The lifetime, and the synchronised time it starts from.
	lifetime := time.Duration(req.GetLifetimeS()) * time.Second
	if lifetime < TokenLifetimeMin || lifetime > TokenLifetimeMax {
		return nil, fmt.Errorf("%w: a lifetime of %d s, not %d to %d", ErrInvalid, req.GetLifetimeS(),
			int64(TokenLifetimeMin/time.Second), int64(TokenLifetimeMax/time.Second))
	}
	now, synchronised := s.clock.Now()
	if !synchronised {
		return nil, ErrNotSynchronised
	}

	// The board's key, made again if its signer file is gone.
	key, fingerprint, err := s.signer()
	if err != nil {
		return nil, err
	}

	// The token, signed whole as its bytes stand.
	id := make([]byte, tokenIDSize)
	rand.Read(id)
	token := &api.Token{Expires: now.Add(lifetime).Unix(), NotBefore: now.Unix(), Id: id, Signer: fingerprint}
	body, err := proto.Marshal(token)
	if err != nil {
		return nil, err
	}
	wire, err := proto.Marshal(&api.SignedToken{Token: body, Signature: ed25519.Sign(key, signed(tokenContext, body))})
	if err != nil {
		return nil, err
	}
	slog.Info("auth: token minted", "id", hex.EncodeToString(id), "expires", time.Unix(token.Expires, 0).UTC())
	return &api.TokenMintReply{Token: base64.RawURLEncoding.EncodeToString(wire), Id: id, Expires: token.Expires}, nil
}

// TokenLogin takes a token's login (ARCH-106): the clock synchronised, the
// token's form and fields whole, its signer's file granted, its signature
// holding, its minting instant not ahead of the clock, its expiry behind it,
// its lifetime within 90 days. A refusal wraps ErrUnauthenticated and is
// logged.
func (s *Store) TokenLogin(text string) (Credential, error) {
	// Only while the clock is synchronised.
	now, synchronised := s.clock.Now()
	if !synchronised {
		return Credential{}, s.refused("token", ErrNotSynchronised)
	}

	// The text, its bounded size, then its messages, whole and known.
	token, signature, err := parseToken(text)
	if err != nil {
		return Credential{}, s.refused("token", err)
	}

	// The signer, by its file, and the signature over the token's bytes.
	key, err := s.granted(s.paths.Signers, token.GetSigner())
	if err != nil {
		return Credential{}, err
	}
	if !ed25519.Verify(key, signed(tokenContext, signature.GetToken()), signature.GetSignature()) {
		return Credential{}, s.refused("token", errors.New("the signature does not hold"))
	}

	// Its time: begun, not ended, and no longer than the bound.
	id := hex.EncodeToString(token.GetId())
	switch {
	case token.GetExpires()-token.GetNotBefore() > int64(TokenLifetimeMax/time.Second):
		err = fmt.Errorf("token %s lives longer than %v", id, TokenLifetimeMax)
	case now.Unix() < token.GetNotBefore():
		err = fmt.Errorf("token %s minted ahead of the clock", id)
	case now.Unix() >= token.GetExpires():
		err = fmt.Errorf("token %s expired", id)
	}
	if err != nil {
		return Credential{}, s.refused("token", err)
	}
	return Credential{Kind: api.Credential_CREDENTIAL_TOKEN, ID: id, Signer: token.GetSigner(),
		Expires: time.Unix(token.GetExpires(), 0), store: s}, nil
}

// parseToken returns a token's message and its signed envelope from its
// text, each field checked against what the .proto defines: base64url
// without padding of at most tokenTextSize characters, no unknown field in
// either message, every field of the Token present, its instants
// positive, its id of 16 bytes, its signer a fingerprint's form.
func parseToken(text string) (*api.Token, *api.SignedToken, error) {
	// The text and the envelope.
	if len(text) > tokenTextSize {
		return nil, nil, fmt.Errorf("a token of %d characters", len(text))
	}
	wire, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil {
		return nil, nil, err
	}
	signature := &api.SignedToken{}
	if err := proto.Unmarshal(wire, signature); err != nil {
		return nil, nil, err
	}

	// The token itself.
	token := &api.Token{}
	if err := proto.Unmarshal(signature.GetToken(), token); err != nil {
		return nil, nil, err
	}
	switch {
	case len(signature.ProtoReflect().GetUnknown()) != 0 || len(token.ProtoReflect().GetUnknown()) != 0:
		return nil, nil, errors.New("a field this server does not know")
	case token.GetExpires() <= 0 || token.GetNotBefore() <= 0:
		// Both after 1970, so that their difference cannot wrap.
		return nil, nil, errors.New("no expiry or minting instant")
	case len(token.GetId()) != tokenIDSize:
		return nil, nil, fmt.Errorf("an id of %d bytes", len(token.GetId()))
	case !isFingerprint(token.GetSigner()):
		return nil, nil, fmt.Errorf("no signer's fingerprint: %q", token.GetSigner())
	}
	return token, signature, nil
}
