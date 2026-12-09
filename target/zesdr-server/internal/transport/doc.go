//
// doc.go: the package documentation of the transports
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

// Package transport carries the protocol's messages (ARCH-100, ARCH-102):
// the board's Unix socket, a stream of frames, each its length as a 32-bit
// number, least significant byte first (FMT-002), then one binary
// message, a frame of length 0 the client's heartbeat; and the connection
// every transport shares, which the WebSocket on /api uses as well:
// hello and login, the sizes of a message before and after the login, the
// close of a connection that has not logged in within 5 s, the caps per
// address and per credential, and the bounded queue of what is sent to it,
// in which a reply is never dropped and an event for every client is
// (ARCH-114).
//
// Its interface: Server, made by New, which serves the Unix socket
// (ServeUnix) and the WebSocket on /api, a handshake that internal/web has
// accepted (ServeWebSocket), and closes every connection at the stop
// (Close). The WebSocket agrees to the subprotocol zesdr.v1, binary, or
// zesdr.v1.json, Protobuf's JSON mapping (SubprotocolBinary,
// SubprotocolJSON). A logged-in connection is a control.Conn, handed to
// control, which dispatches its requests. Only the Unix socket's listener
// sets a Peer's Local (ARCH-103). The client's side on the Unix socket, for
// the board's credential calls: Client, made by DialUnix, one request at a
// time (Call).
//
// Its goroutines: per connection a reader, which serves its messages, a
// writer, which empties its queue, and on the WebSocket the server's ping;
// a Client's heartbeat while a Call waits. It uses internal/config's
// shared constants, internal/auth and internal/control of the module, api,
// and github.com/coder/websocket.
package transport
