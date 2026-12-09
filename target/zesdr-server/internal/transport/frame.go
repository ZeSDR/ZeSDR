//
// frame.go: the framing of the Unix socket, and a transport's link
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

// A link is how a connection's messages travel: a frame each on the Unix
// socket, a WebSocket message each on the WebSocket. The framing of the
// Unix socket (the protocol's page): a frame's length as an unsigned 32-bit
// number, least significant byte first (FMT-002), then that many bytes of
// one binary message; a frame of length 0 holds none and is the client's
// heartbeat (ARCH-107). A frame that claims more than the connection
// takes is refused before a byte of it is read (ARCH-114).

package transport

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
)

// frameHeaderSize is the size of a frame's length.
const frameHeaderSize = 4

// errTooLong is a message longer than its connection takes.
var errTooLong = errors.New("a message longer than the connection takes")

// link carries a connection's messages.
type link interface {
	// receive returns the next message's bytes, at most limit of them, or
	// nil for a heartbeat; a longer message is errTooLong, refused before
	// it is read. Any error ends the connection.
	receive(limit int) ([]byte, error)
	// send writes one message.
	send(message []byte) error
	// close closes the link, at once: receive and send then fail. A second
	// close does nothing.
	close()
}

// frameLink is the Unix socket's framing over a stream.
type frameLink struct {
	conn   net.Conn
	reader *bufio.Reader
}

// newFrameLink returns the framing over conn.
func newFrameLink(conn net.Conn) *frameLink {
	return &frameLink{conn: conn, reader: bufio.NewReader(conn)}
}

// receive reads one frame (link).
func (l *frameLink) receive(limit int) ([]byte, error) {
	// The length, its size checked before the body is read.
	var header [frameHeaderSize]byte
	if _, err := io.ReadFull(l.reader, header[:]); err != nil {
		return nil, err
	}
	size := binary.LittleEndian.Uint32(header[:])
	switch {
	case size == 0:
		return nil, nil
	case uint64(size) > uint64(limit):
		return nil, fmt.Errorf("%w: %d bytes of at most %d", errTooLong, size, limit)
	}

	// The message, its buffer grown as its bytes come, not taken at the
	// size it claims.
	message, err := io.ReadAll(io.LimitReader(l.reader, int64(size)))
	switch {
	case err != nil:
		return nil, err
	case len(message) < int(size):
		return nil, io.ErrUnexpectedEOF
	}
	return message, nil
}

// send writes message as one frame (link).
func (l *frameLink) send(message []byte) error {
	var header [frameHeaderSize]byte
	binary.LittleEndian.PutUint32(header[:], uint32(len(message)))
	buffers := net.Buffers{header[:], message}
	_, err := buffers.WriteTo(l.conn)
	return err
}

// close closes the stream (link).
func (l *frameLink) close() {
	l.conn.Close()
}
