//
// board.go: the board's register blocks, mapped under the radio's lock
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
// The board's devices are /dev/zesdr/<node>, links to UIO devices, or in
// the server's container the devices themselves bound in, with no uioN name;
// so a block's UIO entry is found by its device's number in
// /sys/dev/char/<major>:<minor>, and its map's address and offset there are
// checked against the build's base (ARCH-043). The radio's lock is an
// exclusive flock(2) on the data port's device, taken without waiting
// before any other device is opened, and held for the program's life
// (ARCH-094): every window holds its Board, so that the lock's file stays
// reachable, and is never closed by a finalizer, while any block is in
// use; Close lets the lock go, with every map.
//

package regs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/unix"
)

// The board's directories: the radio's devices, and sysfs's entries by
// device number; a UIO entry's first map, which a block's device maps from
// its start.
const (
	boardDevices = "/dev/zesdr"
	boardSysChar = "/sys/dev/char"
	boardMap     = "maps/map0"
)

// ErrLocked is the radio's lock held by another program: a second server,
// or root's session (ARCH-094).
var ErrLocked = errors.New("the radio's lock is held by another program")

// Board is the board's Space: its directories, the data port's device
// that holds the radio's lock, and the maps made, each by its block's
// window. The server keeps it for its life and closes it at its end.
type Board struct {
	devices, sys string
	lock         *os.File
	maps         map[*mapped][]byte
}

// OpenBoard takes the radio's lock on the data port's UIO device, without
// waiting, and returns the board's blocks' Space (ARCH-094). Returns
// ErrLocked, wrapped, while another program holds it; nothing is left
// open then.
func OpenBoard() (*Board, error) {
	return openBoard(boardDevices, boardSysChar)
}

// openBoard is OpenBoard on the directories devices, of the radio's
// devices, and sys, of sysfs's character devices by number.
func openBoard(devices, sys string) (*Board, error) {
	// The data port's device, its node the build's.
	path := filepath.Join(devices, RficNode)
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}

	// The lock, without waiting.
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, fmt.Errorf("%s: %w", path, ErrLocked)
		}
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &Board{devices: devices, sys: sys, lock: f, maps: map[*mapped][]byte{}}, nil
}

// Open maps the block whose device is devices/node, refusing it unless its
// UIO map holds the build's base and size (Space).
func (b *Board) Open(node string, base, size uint32) (Window, error) {
	// The device: the lock's for the data port, else opened for the map.
	f := b.lock
	if node != RficNode {
		var err error
		if f, err = os.OpenFile(filepath.Join(b.devices, node), os.O_RDWR, 0); err != nil {
			return nil, err
		}
		defer f.Close()
	}

	// Its UIO map, found by the device's number, and the address check.
	length, offset, err := b.uioMap(f, base, size)
	if err != nil {
		return nil, err
	}

	// The map, of which the block is its part, cut at the block's end so
	// that it reaches no other block of the page.
	page, err := unix.Mmap(int(f.Fd()), 0, int(length), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", f.Name(), err)
	}
	w := &mapped{mem: page[offset : offset+size : offset+size], board: b}
	b.maps[w] = page
	return w, nil
}

// release unmaps the window w that Open made (releaser): regs.Open's on a
// refused block, for those opened before it.
func (b *Board) release(w Window) {
	if m, ok := w.(*mapped); ok && b.maps[m] != nil {
		unix.Munmap(b.maps[m])
		delete(b.maps, m)
	}
}

// Close unmaps every block and lets the radio's lock go. No block opened
// in it is used after it.
func (b *Board) Close() error {
	for m, page := range b.maps {
		unix.Munmap(page)
		delete(b.maps, m)
	}
	return b.lock.Close()
}

// uioMap returns the length of f's UIO map and the block's offset in it,
// after the check that the map holds the block at base, size bytes long
// (ARCH-043).
func (b *Board) uioMap(f *os.File, base, size uint32) (length, offset uint32, err error) {
	// The device's entry by its number.
	var st unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &st); err != nil {
		return 0, 0, fmt.Errorf("%s: %w", f.Name(), err)
	}
	entry := filepath.Join(b.sys, fmt.Sprintf("%d:%d", unix.Major(st.Rdev), unix.Minor(st.Rdev)), boardMap)

	// The map's address, offset and length.
	var address uint32
	for _, field := range []struct {
		name  string
		value *uint32
	}{{"addr", &address}, {"offset", &offset}, {"size", &length}} {
		if *field.value, err = readNumber(filepath.Join(entry, field.name)); err != nil {
			return 0, 0, err
		}
	}

	// The block where the build placed it, whole inside the map.
	if uint64(address)+uint64(offset) != uint64(base) || uint64(offset)+uint64(size) > uint64(length) {
		return 0, 0, fmt.Errorf("%s is at 0x%x+0x%x, 0x%x bytes, not at the build's 0x%x, 0x%x bytes",
			f.Name(), address, offset, length, base, size)
	}
	return length, offset, nil
}

// readNumber reads the number in the sysfs file path (C's syntax, 0x for
// hexadecimal), which fits 32 bits.
func readNumber(path string) (uint32, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseUint(strings.TrimSpace(string(text)), 0, 32)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", path, err)
	}
	return uint32(n), nil
}

// mapped is a block as mapped: its bytes, a word read and written whole,
// by one load or store between barriers (sync/atomic's on ARMv7), as a
// device's register asks; and its Board, which holds the lock.
type mapped struct {
	mem   []byte
	board *Board
}

// Read reads the word at offset (Window).
func (m *mapped) Read(offset uint32) uint32 {
	return atomic.LoadUint32(m.word(offset))
}

// Write writes value into the word at offset (Window).
func (m *mapped) Write(offset, value uint32) {
	atomic.StoreUint32(m.word(offset), value)
}

// word returns the word at offset; an offset off a word or outside the
// block is a fault of the program, which panics.
func (m *mapped) word(offset uint32) *uint32 {
	if offset%WordSize != 0 || uint64(offset)+WordSize > uint64(len(m.mem)) {
		panic(fmt.Sprintf("register offset 0x%x outside a block of 0x%x bytes", offset, len(m.mem)))
	}
	return (*uint32)(unsafe.Pointer(&m.mem[offset]))
}
