//
// client.go: the client's side on the Unix socket, for the board's
// credential calls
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

// The client's side of the server's Unix socket (ARCH-096, ARCH-103): one
// connection, which needs no login, and one request at a time. While its
// reply is awaited the client sends the heartbeat, an empty frame every
// heartbeat interval (ARCH-107), so that a long request (clock_reset) does
// not leave the connection silent until the server closes it. Events and
// the server's own empty frames are skipped. The board's credential calls
// use it, nothing else.

package transport

import (
	"context"
	"net"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"

	"zesdr-server/api"
	"zesdr-server/internal/config"
	"zesdr-server/internal/control"
)

// Client is one connection to the server's Unix socket.
type Client struct {
	link   *frameLink
	lastID uint64
}

// DialUnix connects to the server's Unix socket at path; the connection
// needs no login. The caller closes it.
func DialUnix(path string) (*Client, error) {
	conn, err := net.Dial("unix", path)
	if err != nil {
		return nil, err
	}
	return &Client{link: newFrameLink(conn)}, nil
}

// Close closes the connection.
func (c *Client) Close() {
	c.link.close()
}

// Call sends m, its id set to the connection's next, and returns the
// response to it. Until the response comes, the heartbeat goes out every
// heartbeat interval; ctx done ends the wait, the connection closed, with
// ctx's error. A message that does not decode, or a link that fails, ends
// it with its error.
func (c *Client) Call(ctx context.Context, m *api.ClientMessage) (*api.Response, error) {
	// The request, under the next id.
	c.lastID++
	m.Id = c.lastID
	data, err := proto.Marshal(m)
	if err != nil {
		return nil, err
	}
	if err := c.link.send(data); err != nil {
		return nil, err
	}

	// The heartbeat until the response, waited for before Call returns,
	// so that no frame of it follows the next request's.
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() { c.beat(ctx, done, control.HeartbeatInterval) })
	defer wg.Wait()
	defer close(done)

	// The messages until the response with m's id.
	for {
		data, err := c.link.receive(config.MessageSize)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
		if data == nil {
			continue
		}
		reply := &api.ServerMessage{}
		if err := proto.Unmarshal(data, reply); err != nil {
			return nil, err
		}
		if r := reply.GetResponse(); r != nil && reply.GetId() == m.GetId() {
			return r, nil
		}
	}
}

// beat sends an empty frame every period until done is closed; when ctx
// is done first it closes the link, which ends Call's wait.
func (c *Client) beat(ctx context.Context, done <-chan struct{}, period time.Duration) {
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ctx.Done():
			c.link.close()
			return
		case <-ticker.C:
			if c.link.send(nil) != nil {
				return
			}
		}
	}
}
