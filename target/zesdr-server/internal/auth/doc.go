//
// doc.go: the package documentation of the server's credentials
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

// Package auth is the radio server's credentials (ARCH-103 to ARCH-106,
// ARCH-109, ARCH-110): who a connection is, and the files on the card that say
// who may connect, beside the board's own in its store (ARCH-135). There is
// one access level: a Credential says how a connection logged in, never what
// it may do.
//
// Its interface:
//   - Store, the server's credentials on the card and in the board's
//     store (config.Paths): the key and signer files, each looked up by its
//     fingerprint and taken only after the checks of ARCH-104
//     (KeyLogin, TokenLogin, Credential.Check); a key added (AddKey); the
//     board's signing key, made by the first mint, and tokens minted with
//     it (Mint); the web password set and checked, with its growing delay
//     (SetPassword, CheckPassword); the TLS certificate (Certificate).
//   - The key's challenge, for both sides (ARCH-105): NewNonce for the
//     server, Challenge, what the client signs, Fingerprint;
//     KeyLine, a key's OpenSSH line.
//   - Credential, how a connection logged in, and Check, its files looked
//     up again at every heartbeat (ARCH-104, ARCH-106).
//   - Clock, the synchronised time that tokens are minted and checked by
//     (ARCH-106, ARCH-112): the server's internal/clock implements it, so
//     that this package imports neither SNTP nor the system clock's
//     calls, and its tests set the time.
//
// Its errors wrap ErrUnauthenticated (a login refused), ErrNotSynchronised (a
// mint or a token while the clock is not synchronised), ErrInvalid (a
// request's argument out of its range or form), ErrNotProvisioned (no web
// password on the card, or one of another form) and ErrBusy (a password set
// while another hashes), for the reply's codes; a password set cancelled
// before its write returns its context's error; a wrong web password, or a
// check refused while its delay lasts or after it waited for its turn too
// long, is a *RetryError, which says when to try again. LogRefusal logs a
// login another package refused through the same bounded log.
//
// It has no goroutine. Its keys and its tokens are Ed25519, its
// certificate ECDSA P-256, its password's hash PBKDF2-HMAC-SHA256, all of
// them Go's own crypto; a key file's OpenSSH line is read by its own code
// (ARCH-104). It uses config of the module, and api.
package auth
