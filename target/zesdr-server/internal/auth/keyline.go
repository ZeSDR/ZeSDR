//
// keyline.go: a key's OpenSSH line, read and written by the module's own
// code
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

// A key file and a signer file hold one OpenSSH line of an Ed25519 key,
// as an id_ed25519.pub holds it: "ssh-ed25519", a space or a tab, the
// base64 of the key's wire form, and a comment after another space or tab,
// which is ignored (ARCH-104); spaces and tabs around the line, and its
// end of line, are taken off. The wire form is SSH's (RFC 4253, section
// 6.6; RFC 8709): the string "ssh-ed25519" and the 32-byte key, each
// behind its length as a 32-bit number, most significant byte first. The
// line is read here, every length and the type checked (ARCH-104).

package auth

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// keyType is the type of the one kind of key taken: the line's first word
// and the wire form's first string.
const keyType = "ssh-ed25519"

// keyLineBlanks are what separates a line's words, as OpenSSH has it, and
// keyLineEnds what is taken off around the line besides.
const (
	keyLineBlanks = " \t"
	keyLineEnds   = " \t\r\n"
)

// wireLengthSize is the size of a string's length in the wire form.
const wireLengthSize = 4

// keyWireSize is the size of an Ed25519 key's wire form: two lengths, the
// type and the key.
const keyWireSize = 2*wireLengthSize + len(keyType) + ed25519.PublicKeySize

// KeyLine returns a key's OpenSSH line, ended by a newline and without a
// comment, as a signer's file holds it and a key file may.
func KeyLine(key ed25519.PublicKey) []byte {
	wire := make([]byte, 0, keyWireSize)
	wire = appendWireString(wire, []byte(keyType))
	wire = appendWireString(wire, key)
	return []byte(keyType + " " + base64.StdEncoding.EncodeToString(wire) + "\n")
}

// appendWireString returns b with s appended in the wire form: its length,
// then its bytes.
func appendWireString(b, s []byte) []byte {
	b = binary.BigEndian.AppendUint32(b, uint32(len(s)))
	return append(b, s...)
}

// parseKeyLine returns the Ed25519 key of one OpenSSH line: the type, the
// wire form's base64 and an optional comment, separated by spaces or
// tabs, with spaces, tabs and an end of line around them. Options in
// front of the type, a second line, another type, a wire form whose
// lengths do not hold or that carries anything after the key, are
// refused.
func parseKeyLine(data []byte) (ed25519.PublicKey, error) {
	// One line.
	line := strings.Trim(string(data), keyLineEnds)
	if strings.ContainsAny(line, "\r\n") {
		return nil, errors.New("more than one line")
	}

	// Its words: the type, the wire form's base64, the comment's words.
	words := strings.FieldsFunc(line, func(c rune) bool { return strings.ContainsRune(keyLineBlanks, c) })
	if len(words) < 2 {
		return nil, errors.New("no type and key")
	}
	if words[0] != keyType {
		return nil, fmt.Errorf("a key line of type %.40q, not %s", words[0], keyType)
	}
	wire, err := base64.StdEncoding.Strict().DecodeString(words[1])
	if err != nil {
		return nil, fmt.Errorf("the key is no base64: %w", err)
	}
	return parseKeyWire(wire)
}

// parseKeyWire returns the key of an Ed25519 key's wire form: the type,
// then the key of its exact size, and nothing after it.
func parseKeyWire(wire []byte) (ed25519.PublicKey, error) {
	// The type, the same as the line's.
	name, rest, err := wireString(wire)
	if err != nil {
		return nil, err
	}
	if string(name) != keyType {
		return nil, fmt.Errorf("a key of type %.40q, not %s", name, keyType)
	}

	// The key, of its size, and nothing after it.
	key, rest, err := wireString(rest)
	if err != nil {
		return nil, err
	}
	if len(key) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("a key of %d bytes, not %d", len(key), ed25519.PublicKeySize)
	}
	if len(rest) != 0 {
		return nil, fmt.Errorf("%d bytes after the key", len(rest))
	}
	return ed25519.PublicKey(key), nil
}

// wireString returns the string at the start of b in the wire form and
// what follows it; an error if b ends inside its length or its bytes. The
// length is compared as a 64-bit number, so that no length wraps on the
// board's 32-bit words.
func wireString(b []byte) (s, rest []byte, err error) {
	if len(b) < wireLengthSize {
		return nil, nil, fmt.Errorf("the key's wire form ends inside a length, %d bytes left", len(b))
	}
	n := binary.BigEndian.Uint32(b)
	b = b[wireLengthSize:]
	if uint64(n) > uint64(len(b)) {
		return nil, nil, fmt.Errorf("a string of %d bytes in the key's wire form, %d left", n, len(b))
	}
	return b[:n], b[n:], nil
}
