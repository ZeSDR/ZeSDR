//
// websocket.go: the WebSocket on /api, a transport's link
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

// The WebSocket on /api (the protocol's page, "Transports and framing"),
// on github.com/coder/websocket: a handshake that web has accepted (TLS,
// the origin, the web password) agrees to one of the two subprotocols,
// zesdr.v1, a binary message of Protobuf's encoding each, or
// zesdr.v1.json, a text message of its JSON mapping each, or is refused;
// then it is the connection every transport shares. Its heartbeat is the
// server's ping, every heartbeat interval, which a client's library, a
// browser's too, answers with its pong by itself (ARCH-107): a pong is the
// client's sign of life. A message longer than the connection takes ends
// it before more than that is read (ARCH-114).

package transport

import (
	"context"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"zesdr-server/api"
	"zesdr-server/internal/auth"
	"zesdr-server/internal/control"
)

// The subprotocols, in the server's order of preference: a client that
// offers both gets the binary one.
const (
	SubprotocolBinary = "zesdr.v1"
	SubprotocolJSON   = "zesdr.v1.json"
)

// subprotocolHeader is the handshake's header that offers them.
const subprotocolHeader = "Sec-WebSocket-Protocol"

// busyRetryAfter is the Retry-After, in seconds, of a handshake refused
// over its cap or while the server stops.
const busyRetryAfter = "1"

// ServeWebSocket takes a handshake on /api that web has accepted (TLS,
// the origin): cred is the web password's credential when the handshake
// carried it, which logs the connection in, else the zero Credential, and
// the connection logs in with a key or a token. A handshake that offers
// neither subprotocol is refused with 400; one over its address's or its
// credential's cap (ARCH-114), or that comes while the server stops, with
// 503 and Retry-After, its place checked and taken before the 101; one the
// library refuses is answered by it. It returns once the connection is
// served, on goroutines of its own.
func (s *Server) ServeWebSocket(w http.ResponseWriter, r *http.Request, cred auth.Credential) {
	// One of the subprotocols, or the handshake refused.
	subprotocol := agree(r.Header.Values(subprotocolHeader))
	if subprotocol == "" {
		http.Error(w, fmt.Sprintf("offer the subprotocol %s or %s", SubprotocolBinary, SubprotocolJSON),
			http.StatusBadRequest)
		return
	}

	// Its place under the caps, from the client's address, logged in from
	// its start by the web password; else refused before the 101.
	remote, _ := netip.ParseAddrPort(r.RemoteAddr)
	peer := control.Peer{ID: s.control.NextPeerID(), Remote: remote.Addr().Unmap(), Credential: cred}
	c := s.reserve(subprotocol, peer, cred.Kind != api.Credential_CREDENTIAL_NONE)
	if c == nil {
		w.Header().Set("Retry-After", busyRetryAfter)
		http.Error(w, "too many connections, or the server stops", http.StatusServiceUnavailable)
		return
	}

	// The handshake; the library checks the origin as well, a weaker
	// check than web's (the host alone), so that it refuses nothing web
	// took. A connection the server no longer takes, as it began to stop
	// meanwhile, is closed at once.
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{subprotocol}})
	if err != nil {
		s.release(c)
		return
	}
	c.link = newWebSocketLink(ws, subprotocol)
	if !s.launch(c) {
		ws.CloseNow()
	}
}

// agree returns the first of the server's subprotocols that the values
// of the handshake's header offer, each a list separated by commas; ""
// when they offer neither.
func agree(values []string) string {
	var offered []string
	for _, value := range values {
		for _, token := range strings.Split(value, ",") {
			offered = append(offered, strings.TrimSpace(token))
		}
	}
	for _, subprotocol := range []string{SubprotocolBinary, SubprotocolJSON} {
		for _, token := range offered {
			if token == subprotocol {
				return subprotocol
			}
		}
	}
	return ""
}

// webSocketLink is the WebSocket as a connection's link.
type webSocketLink struct {
	ws *websocket.Conn
	// kind is every message's: binary on zesdr.v1, text on zesdr.v1.json.
	kind      websocket.MessageType
	closeOnce sync.Once
	// closed is closed when the closing handshake that close began has
	// ended; serve waits for it.
	closed chan struct{}
}

// newWebSocketLink returns the link over ws, whose agreed subprotocol is
// subprotocol.
func newWebSocketLink(ws *websocket.Conn, subprotocol string) *webSocketLink {
	kind := websocket.MessageBinary
	if subprotocol == SubprotocolJSON {
		kind = websocket.MessageText
	}
	return &webSocketLink{ws: ws, kind: kind, closed: make(chan struct{})}
}

// receive reads one message, at most limit bytes of it (link): a longer
// one, or one of the other kind, ends the connection. The WebSocket has no
// heartbeat frame of the client's: its pongs are ping's.
func (l *webSocketLink) receive(limit int) ([]byte, error) {
	l.ws.SetReadLimit(int64(limit))
	kind, message, err := l.ws.Read(context.Background())
	switch {
	case err != nil:
		return nil, err
	case kind != l.kind:
		return nil, fmt.Errorf("a %v message on a connection of %v messages", kind, l.kind)
	}
	return message, nil
}

// send writes message as one message of the link's kind (link).
func (l *webSocketLink) send(message []byte) error {
	return l.ws.Write(context.Background(), l.kind, message)
}

// close starts the WebSocket's closing handshake, which ends receive and
// send at once, and closes the connection once the client has answered,
// or after the library's time-out, then closes closed (link). A second
// close does nothing.
func (l *webSocketLink) close() {
	l.closeOnce.Do(func() {
		go func() {
			defer close(l.closed)
			l.ws.Close(websocket.StatusNormalClosure, "")
		}()
	})
}

// ping sends the server's ping every checkEvery until c closes; each pong,
// awaited for one period at most, is c's heartbeat (ARCH-107), as a frame
// is on the Unix socket.
func (l *webSocketLink) ping(c *conn) {
	ticker := time.NewTicker(c.server.checkEvery)
	defer ticker.Stop()
	for {
		select {
		case <-c.closing:
			return
		case <-ticker.C:
		}
		ctx, cancel := context.WithTimeout(context.Background(), c.server.checkEvery)
		err := l.ws.Ping(ctx)
		cancel()
		if err == nil {
			c.lastFrame.Store(c.server.now())
			c.beat()
		}
	}
}
