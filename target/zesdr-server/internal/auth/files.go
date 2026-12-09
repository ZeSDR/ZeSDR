//
// files.go: the credentials' files, read with their checks and written
// whole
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

// A key or a signer is a file named by its fingerprint, holding one
// OpenSSH line (ARCH-104, ARCH-106). It is opened by the one name the
// presented key or the token names, with no scan, no cache and no list,
// and taken only if it is a regular file, not a link, the server's user's
// or root's, writable by no one else, its key hashing to its name. Every
// file the server writes is written as a new file, synced, and renamed over
// the old (config.Paths.WriteFile, ARCH-111).

package auth

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// The bounds of what a file may hold: a key's or a signer's OpenSSH line
// with its comment; the server's other files (a PEM key or certificate,
// the password's hash).
const (
	keyFileSize   = 4 << 10
	stateFileSize = 16 << 10
)

// The modes of the files the server writes: a public one, a secret one.
// On the card, VFAT keeps neither; the board's store keeps both (ARCH-111).
const (
	publicMode = 0o644
	secretMode = 0o600
	dirMode    = 0o755
)

// othersWrite is the mode's bits that let a group or others write a file.
const othersWrite = 0o022

// Fingerprint returns a key's fingerprint, the name of its file: the
// SHA-256 of the raw 32-byte Ed25519 public key in lower-case hex
// (ARCH-104).
func Fingerprint(key ed25519.PublicKey) string {
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:])
}

// isFingerprint reports whether name is a fingerprint's form, 64
// lower-case hex digits, and so a name that stays in its directory.
func isFingerprint(name string) bool {
	if len(name) != 2*sha256.Size {
		return false
	}
	for _, c := range name {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// readChecked returns a file's bytes if it is a regular file, not a link,
// belonging to uid or root, writable by no one else, and of at most size
// bytes (ARCH-104); else an error that says which check failed. A file
// that does not exist gives an error that wraps fs.ErrNotExist.
func readChecked(path string, uid uint32, size int) ([]byte, error) {
	// Opened without following a link, and without waiting on a FIFO.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, syscall.ELOOP) {
		return nil, fmt.Errorf("%s: a link", path)
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	// The file itself: its kind, its owner and its mode.
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: not a regular file", path)
	}
	if owner := info.Sys().(*syscall.Stat_t).Uid; owner != uid && owner != 0 {
		return nil, fmt.Errorf("%s: belongs to uid %d", path, owner)
	}
	if info.Mode().Perm()&othersWrite != 0 {
		return nil, fmt.Errorf("%s: writable by others (mode %04o)", path, info.Mode().Perm())
	}

	// Its bytes, no more than size.
	data, err := io.ReadAll(io.LimitReader(f, int64(size)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > size {
		return nil, fmt.Errorf("%s: longer than %d bytes", path, size)
	}
	return data, nil
}

// lookupKey returns the key in dir's file named fingerprint, taken only
// as ARCH-104 says: the file's checks (readChecked, against uid), one
// OpenSSH line of an Ed25519 key, and that key hashing to the name.
func lookupKey(dir, fingerprint string, uid uint32) (ed25519.PublicKey, error) {
	// The name: a fingerprint's form, which cannot leave dir.
	if !isFingerprint(fingerprint) {
		return nil, fmt.Errorf("%q: no fingerprint", fingerprint)
	}
	path := filepath.Join(dir, fingerprint)

	// The file and its line.
	data, err := readChecked(path, uid, keyFileSize)
	if err != nil {
		return nil, err
	}
	key, err := parseKeyLine(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	// The key under its own name.
	if Fingerprint(key) != fingerprint {
		return nil, fmt.Errorf("%s: holds the key %s", path, Fingerprint(key))
	}
	return key, nil
}

// refusalLogInterval is the least time between two lines of the
// refusals' log: a login costs the network nothing, so the log is bounded.
const refusalLogInterval = time.Second

// refusalLog limits the refusals' log to one line in refusalLogInterval,
// which counts the refusals not logged since the line before.
type refusalLog struct {
	mu       sync.Mutex
	last     time.Time
	unlogged int
}

// refused logs a credential or a credential's file that was not taken, and
// why (ARCH-104), at most once in refusalLogInterval, and returns err
// wrapped as ErrUnauthenticated.
func (s *Store) refused(what string, err error) error {
	s.refusals.log(what, err, time.Now())
	return fmt.Errorf("%w: %s: %w", ErrUnauthenticated, what, err)
}

// LogRefusal logs a login that another package refused, what and why (a
// WebSocket's origin, ARCH-109), through the refusals' log, at most a line
// in refusalLogInterval.
func (s *Store) LogRefusal(what string, err error) {
	s.refusals.log(what, err, time.Now())
}

// log logs one refusal at now, unless a line went out less than
// refusalLogInterval before, in which case it is only counted.
func (l *refusalLog) log(what string, err error, now time.Time) {
	l.mu.Lock()
	if !l.last.IsZero() && now.Sub(l.last) < refusalLogInterval {
		l.unlogged++
		l.mu.Unlock()
		return
	}
	unlogged := l.unlogged
	l.last, l.unlogged = now, 0
	l.mu.Unlock()
	slog.Warn("auth: refused", "what", what, "reason", err, "refusals not logged before", unlogged)
}
