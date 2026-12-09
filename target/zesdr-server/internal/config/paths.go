//
// paths.go: the server's files, in its directory on the card, its folder of
// the board's store and /run/zesdr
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

// The server's configuration and state are files in three places
// (ARCH-111): its directory on the card, which zesdr-launch binds into the
// container at its own path (ARCH-113) and which is read-only but within
// the window of a credential call (ARCH-134); its folder of the board's
// store, what is the board's own (ARCH-135); and /run/zesdr, in memory.
// Each name is written here once, and every file the server writes is
// written whole by Paths.WriteFile. The writes end at the stop's first
// step (Paths.Close), so that nothing is written to a card that may be
// going out (ARCH-117).

package config

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// The server's three places on the board (ARCH-111): its directory on the
// card, its folder of the board's store (ARCH-135), and the directory in
// memory that holds its Unix socket.
const (
	CardDirectory   = "/media/sd/zesdr-server"
	StoreDirectory  = "/persistent/apps/zesdr-server"
	MemoryDirectory = "/run/zesdr"
)

// ErrStopping is a write of the server's refused once the stop has begun
// (Paths.Close, ARCH-117).
var ErrStopping = errors.New("the server is stopping: nothing more is written")

// Paths names the server's files in its three places (ARCH-111), and
// writes them until Close. NewPaths makes it; its copies share the
// writes.
type Paths struct {
	// On the card, written only within a credential call's window
	// (ARCH-134). Pages holds pages in place of the login's defaults
	// (ARCH-109).
	Pages string
	// Keys holds the granted keys, a file per fingerprint (ARCH-104).
	Keys string
	// Signers holds the tokens' signers, a file per fingerprint (ARCH-106).
	Signers string
	// WebPassword is the web password's salted PBKDF2 hash (ARCH-109).
	WebPassword string

	// In the board's store (ARCH-135). SigningKey is the board's own
	// Ed25519 signing key (ARCH-106).
	SigningKey string
	// Certificate and CertificateKey are the TLS certificate and its ECDSA
	// P-256 key (ARCH-110).
	Certificate    string
	CertificateKey string

	// In memory. ClockFloor is the highest synchronised time the clock
	// reached (ARCH-112).
	ClockFloor string

	// writes is the server's writes, shared by every copy.
	writes *writes
}

// writes lets the server's writes run, any number at once, until it is
// closed.
type writes struct {
	mu     sync.RWMutex
	closed bool
}

// NewPaths returns the files of the server's state in its directory on
// the card, card, its folder of the store, store, and its directory in
// memory, memory: CardDirectory, StoreDirectory and MemoryDirectory on the
// board, temporary directories in a test.
func NewPaths(card, store, memory string) Paths {
	return Paths{
		Pages:          filepath.Join(card, "pages"),
		Keys:           filepath.Join(card, "keys"),
		Signers:        filepath.Join(card, "signers"),
		WebPassword:    filepath.Join(card, "web-password"),
		SigningKey:     filepath.Join(store, "signing-key"),
		Certificate:    filepath.Join(store, "certificate.pem"),
		CertificateKey: filepath.Join(store, "certificate-key.pem"),
		ClockFloor:     filepath.Join(memory, "clock-floor"),
		writes:         &writes{},
	}
}

// Close ends the writes: it returns once those under way have ended, and
// every later one is refused with ErrStopping. The stop's first step
// (ARCH-117).
func (p Paths) Close() {
	p.writes.mu.Lock()
	defer p.writes.mu.Unlock()
	p.writes.closed = true
}

// open holds the writes open for one write, and returns the function that
// lets them go; ErrStopping once they are closed.
func (p Paths) open() (func(), error) {
	p.writes.mu.RLock()
	if p.writes.closed {
		p.writes.mu.RUnlock()
		return nil, ErrStopping
	}
	return p.writes.mu.RUnlock, nil
}

// Remove removes the file at path, one of the server's; ErrStopping once
// the writes are closed.
func (p Paths) Remove(path string) error {
	done, err := p.open()
	if err != nil {
		return err
	}
	defer done()
	return os.Remove(path)
}

// Mkdir makes the directory dir, one of the server's, where it is missing,
// with mode: made at its first file, as the card is read-only at the
// start (keys/ and signers/, ARCH-134). One that exists is taken only as a
// real directory, no link; ErrStopping once the writes are closed.
func (p Paths) Mkdir(dir string, mode os.FileMode) error {
	// The writes open for this one.
	done, err := p.open()
	if err != nil {
		return err
	}
	defer done()

	// Made, or taken as it is when it is a directory.
	if err := os.Mkdir(dir, mode); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s: not a directory", dir)
	}
	return nil
}

// WriteFile writes data as path's new content, path one of the server's: a
// new file beside it, written, synced and renamed over path, its directory
// synced, so that no reader takes a half-written file (ARCH-111). A failure
// removes the new file and leaves path as it was; once the writes are
// closed, it writes nothing and returns ErrStopping. mode is the new
// file's, which VFAT ignores.
func (p Paths) WriteFile(path string, data []byte, mode os.FileMode) error {
	// The writes open for this one.
	done, err := p.open()
	if err != nil {
		return err
	}
	defer done()

	// A new file beside path, under a name no one else has.
	dir := filepath.Dir(path)
	temp := filepath.Join(dir, "."+filepath.Base(path)+"."+rand.Text())
	f, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}

	// Its content written and stored before the rename.
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temp, path)
	}
	if err != nil {
		os.Remove(temp)
		return err
	}

	// The rename itself stored.
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
