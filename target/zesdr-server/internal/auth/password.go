//
// password.go: the web password, its hash on the card and its check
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

// The browser's login is by one password alone (ARCH-109), the card's,
// kept as a salted PBKDF2-HMAC-SHA256 hash in web-password on the card and
// set only from the Unix socket (password set, of kind KIND_LOCAL). A
// check that slow cannot run on every request: after one good check, a
// keyed hash of the accepted password and of the file that accepted it,
// keyed afresh at every start, is compared in constant time. A wrong
// password costs its sender a growing delay before its next check: an
// IPv4 address, or the /64 of an IPv6 address, so that the addresses a
// host takes in its network share one delay (ARCH-109; the web's
// connection caps bound a flood from many senders, ARCH-114). While it
// lasts, a check is refused at once, unhashed and uncounted, with the time
// to try again, as the wrong password itself is. One check is hashed at a
// time; the others wait for it in turn, each at most passwordCheckWait, and
// a check still waiting then is refused to try again. A sender's delay is
// looked at again once its check's turn has come, so that no number of its
// requests in parallel tries more passwords than its delays allow. The
// password itself is never logged, and a wrong one is logged through the
// refusals' log, at most a line a second.

package auth

import (
	"context"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"zesdr-server/api"
	"zesdr-server/internal/config"
)

// The hash's parameters: 50 000 iterations of PBKDF2-HMAC-SHA256 (the
// strength rests on the card's random password, ARCH-109), a 16-byte salt,
// a 32-byte hash. A file's own count is
// taken up to ten times this, so that a file made by hand cannot hold a
// check for ever.
const (
	passwordIterations    = 50_000
	passwordIterationsMax = 10 * passwordIterations
	passwordSaltSize      = 16
	passwordHashSize      = sha256.Size
	passwordScheme        = "pbkdf2-sha256"
)

// The growing delay after a wrong password: the first, doubled with each
// further failure up to the most; the failures of a sender forgotten
// after an hour without one.
const (
	PasswordDelayFirst = time.Second
	PasswordDelayMax   = time.Minute
	passwordForget     = time.Hour
)

// passwordCheckWait is the longest a check waits for its turn to be
// hashed; a check still waiting then is refused to try again.
const passwordCheckWait = 2 * time.Second

// passwordIPv6SenderBits is the length of the IPv6 prefix whose addresses
// are one sender, sharing one delay (ARCH-109).
const passwordIPv6SenderBits = 64

// passwordState is the web password's state in memory.
type passwordState struct {
	// key keys the accepted hash; new at every start.
	key [sha256.Size]byte
	// set is held by the one password set under way, and never waited for.
	set sync.Mutex
	// mu guards accepted and the delays.
	mu sync.Mutex
	// accepted is the keyed hash of the last password and file that a
	// slow check accepted; valid is whether there is one.
	accepted [sha256.Size]byte
	valid    bool
	// bySender holds the delays, keyed by sender().
	bySender map[netip.Addr]*backoff
	// check holds the one slow check under way: a channel of one place,
	// so that the others wait for it in turn, and with a time-out.
	check chan struct{}
}

// RetryError is a wrong password, or a password check refused unhashed
// while its delay lasts or after it waited passwordCheckWait for its
// turn: After is the time to
// try again in, a web page's Retry-After. It wraps ErrUnauthenticated.
type RetryError struct {
	After time.Duration
}

// Error says that the check was refused, and when to try again.
func (e *RetryError) Error() string {
	return fmt.Sprintf("%v: the web password refused, try again in %v", ErrUnauthenticated, e.After)
}

// Unwrap returns ErrUnauthenticated.
func (e *RetryError) Unwrap() error {
	return ErrUnauthenticated
}

// backoff is the delay that failures have earned.
type backoff struct {
	// failures counts them since the last forgetting.
	failures int
	// last is the last failure; next the earliest instant of the next check.
	last, next time.Time
}

// storedPassword is web-password's content: its iterations, salt and hash.
type storedPassword struct {
	iterations int
	salt, hash []byte
}

// newPasswordState returns the state of a server's start: nothing
// accepted, no failure, the in-memory hash keyed afresh (ARCH-109).
func newPasswordState() *passwordState {
	p := &passwordState{bySender: map[netip.Addr]*backoff{}, check: make(chan struct{}, 1)}
	rand.Read(p.key[:])
	return p
}

// SetPassword sets the web password anew (password set, of kind
// KIND_LOCAL): its hash written to web-password, the accepted hash
// discarded, so that every connection the old one admitted ends at its next
// heartbeat (Credential.Check). An empty password is refused with
// ErrInvalid: there is no empty one. One set runs at a
// time: another while one hashes is refused with ErrBusy, so that no number
// of requests hashes at once. A set whose ctx ends before its hash is
// written writes nothing and returns ctx's error: what it reports is what it
// wrote.
func (s *Store) SetPassword(ctx context.Context, req *api.PasswordSetRequest) error {
	// A password at all, and no other set under way.
	password := req.GetPassword()
	if password == "" {
		return fmt.Errorf("%w: an empty password", ErrInvalid)
	}
	if !s.password.set.TryLock() {
		return ErrBusy
	}
	defer s.password.set.Unlock()

	// Its salted hash, written whole.
	salt := make([]byte, passwordSaltSize)
	rand.Read(salt)
	hash, err := pbkdf2.Key(sha256.New, password, salt, passwordIterations, passwordHashSize)
	if err != nil {
		return err
	}
	line := fmt.Sprintf("%s %d %s %s\n", passwordScheme, passwordIterations,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(hash))
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.paths.WriteFile(s.paths.WebPassword, []byte(line), secretMode); err != nil {
		return err
	}

	// The old password's accepted hash gone.
	s.password.mu.Lock()
	s.password.valid = false
	s.password.mu.Unlock()
	slog.Info("auth: web password set")
	return nil
}

// Provisioned reports whether the card holds a web password that can be
// checked: without one, every page is the not provisioned page, and no
// login is asked (ARCH-109). A file of another form is no password.
func (s *Store) Provisioned() bool {
	_, _, err := s.readPassword()
	return err == nil
}

// CheckPassword takes the web password of a request from remote, the user
// name of its Basic credentials ignored (ARCH-109). The password accepted
// before is taken at once. Any other is refused at once with a
// *RetryError while the delay that the failures of remote's sender, its
// IPv4 address or its IPv6 /64, have earned lasts;
// else it waits for its turn, at most passwordCheckWait (a *RetryError
// after it), and is hashed and compared. A wrong one is a *RetryError with
// the delay it earned, logged without itself; with no password on the
// card, or one of another form, the error wraps ErrNotProvisioned.
func (s *Store) CheckPassword(remote netip.Addr, password string) (Credential, error) {
	// The card's hash, read at every check: a file replaced or removed
	// counts at once.
	stored, digest, err := s.readPassword()
	if err != nil {
		return Credential{}, err
	}
	credential := Credential{Kind: api.Credential_CREDENTIAL_PASSWORD, ID: passwordID, store: s, password: digest}

	// The accepted password, in constant time.
	mac := s.password.mac(digest, password)
	if s.password.isAccepted(mac) {
		return credential, nil
	}

	// Any other: none while the delay of remote's sender lasts.
	remote = remote.Unmap()
	from := sender(remote)
	if wait := s.password.wait(from, time.Now()); wait > 0 {
		return Credential{}, &RetryError{After: wait}
	}

	// One check at a time, in turn; the sender's delay looked at again, as
	// a check of its own may have failed while this one waited.
	if !s.password.lockCheck() {
		return Credential{}, &RetryError{After: PasswordDelayFirst}
	}
	defer s.password.unlockCheck()
	if wait := s.password.wait(from, time.Now()); wait > 0 {
		return Credential{}, &RetryError{After: wait}
	}
	hash, err := pbkdf2.Key(sha256.New, password, stored.salt, stored.iterations, len(stored.hash))
	if err != nil {
		return Credential{}, err
	}

	// Right: accepted from now on, the sender's failures forgotten.
	if subtle.ConstantTimeCompare(hash, stored.hash) == 1 {
		s.password.accept(mac, from)
		return credential, nil
	}

	// Wrong: the sender's delay grows, and the failure is logged with the
	// address.
	delay := s.password.fail(from, time.Now())
	s.refusals.log("web password", fmt.Errorf("a wrong one from %v, the next check in %v", remote, delay), time.Now())
	return Credential{}, &RetryError{After: delay}
}

// readPassword returns web-password's content and the SHA-256 of its
// bytes, the file read with the checks of every credential's file. Its
// errors wrap ErrNotProvisioned and ErrUnauthenticated; a file that is
// there but refused, or of another form, is logged as a refusal.
func (s *Store) readPassword() (storedPassword, [sha256.Size]byte, error) {
	// The file, there, and taken.
	stored, digest, err := s.parsePassword()
	switch {
	case errors.Is(err, os.ErrNotExist):
		return stored, digest, fmt.Errorf("%w: %w: %w", ErrNotProvisioned, ErrUnauthenticated, err)
	case err != nil:
		return stored, digest, fmt.Errorf("%w: %w", ErrNotProvisioned, s.refused("web password file", err))
	}
	return stored, digest, nil
}

// parsePassword returns web-password's content and the SHA-256 of its
// bytes: the file read with its checks, then its one line, the scheme, the
// iterations, the salt and the hash, each checked against its form.
func (s *Store) parsePassword() (storedPassword, [sha256.Size]byte, error) {
	// The file.
	var stored storedPassword
	data, err := readChecked(s.paths.WebPassword, s.uid, stateFileSize)
	if err != nil {
		return stored, [sha256.Size]byte{}, err
	}
	digest := sha256.Sum256(data)

	// Its one line: the scheme, the iterations, the salt and the hash.
	fields := strings.Fields(string(data))
	malformed := fmt.Errorf("%s: not %q, iterations, salt and hash", s.paths.WebPassword, passwordScheme)
	if len(fields) != 4 || fields[0] != passwordScheme {
		return stored, digest, malformed
	}
	stored.iterations, err = strconv.Atoi(fields[1])
	if err != nil || stored.iterations < 1 || stored.iterations > passwordIterationsMax {
		return stored, digest, malformed
	}
	stored.salt, err = base64.RawStdEncoding.DecodeString(fields[2])
	if err != nil || len(stored.salt) == 0 {
		return stored, digest, malformed
	}
	stored.hash, err = base64.RawStdEncoding.DecodeString(fields[3])
	if err != nil || len(stored.hash) != passwordHashSize {
		return stored, digest, malformed
	}
	return stored, digest, nil
}

// mac returns the keyed hash of a password and of the digest of the file
// it is checked against.
func (p *passwordState) mac(digest [sha256.Size]byte, password string) [sha256.Size]byte {
	h := hmac.New(sha256.New, p.key[:])
	h.Write(digest[:])
	h.Write([]byte(password))
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	return sum
}

// isAccepted reports, in constant time, whether mac is the accepted hash.
func (p *passwordState) isAccepted(mac [sha256.Size]byte) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.valid && subtle.ConstantTimeCompare(mac[:], p.accepted[:]) == 1
}

// accept keeps mac as the accepted hash and forgets from's failures.
func (p *passwordState) accept(mac [sha256.Size]byte, from netip.Addr) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.accepted, p.valid = mac, true
	delete(p.bySender, from)
}

// sender returns the sender whose delay remote's checks count against
// (ARCH-109): an IPv4 address itself, an IPv6 address's /64 as its first
// address, its zone dropped.
func sender(remote netip.Addr) netip.Addr {
	remote = remote.Unmap()
	if !remote.Is6() {
		return remote
	}
	// Prefix fails only for more bits than the address has.
	prefix, _ := remote.Prefix(passwordIPv6SenderBits)
	return prefix.Addr()
}

// lockCheck waits for the turn to hash, at most passwordCheckWait, and
// reports whether it came; unlockCheck ends it.
func (p *passwordState) lockCheck() bool {
	select {
	case p.check <- struct{}{}:
		return true
	case <-time.After(passwordCheckWait):
		return false
	}
}

// unlockCheck ends the turn that lockCheck gave.
func (p *passwordState) unlockCheck() {
	<-p.check
}

// wait returns how long, from now, the next check of the sender from must
// wait: its delay, if any.
func (p *passwordState) wait(from netip.Addr, now time.Time) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if b, ok := p.bySender[from]; ok {
		return b.next.Sub(now)
	}
	return 0
}

// fail counts a wrong password of the sender from at now, drops the
// senders whose failures are forgotten, and returns the delay from's next
// check waits.
func (p *passwordState) fail(from netip.Addr, now time.Time) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()

	// The senders quiet for longer than the forgetting, dropped, so that
	// the map holds only what a delay still needs.
	for other, b := range p.bySender {
		if now.Sub(b.last) > passwordForget {
			delete(p.bySender, other)
		}
	}

	// The failure, from's.
	b, ok := p.bySender[from]
	if !ok {
		b = &backoff{}
		p.bySender[from] = b
	}
	return b.fail(now)
}

// fail counts one failure at now, the count restarted after the
// forgetting, and returns the delay it earns: PasswordDelayFirst, doubled
// with each further failure, at most PasswordDelayMax.
func (b *backoff) fail(now time.Time) time.Duration {
	if now.Sub(b.last) > passwordForget {
		b.failures = 0
	}
	b.failures++
	b.last = now
	delay := config.Doubling(PasswordDelayFirst, PasswordDelayMax, b.failures)
	b.next = now.Add(delay)
	return delay
}
