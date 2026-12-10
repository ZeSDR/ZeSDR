//
// server.go: HTTPS on 443 and the redirect on 80, their servers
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

// The web's two HTTP servers: HTTPS, which serves /api and the web root,
// and port 80's, which redirects to it. Both offer HTTP/1 alone, in every
// build (ARCH-096), count their connections under the caps (caps.go), and
// bound a client (ARCH-114): its TLS handshake and a request's header
// within 5 s, an idle keep-alive 30 s, a response written within 60 s, a
// deadline set per response, so that a WebSocket, once taken, is
// transport's and bound by the protocol's rules alone. The stop gives the
// handlers under way until the stop's bound, then closes what is left.

package web

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"zesdr-server/internal/auth"
)

// The bounds of a connection (ARCH-114): the time for its TLS handshake
// and a request's header, which net/http takes for both; the time it may
// wait for its next request; the time a response is written in; and the
// headers' size, far beyond Basic credentials and a WebSocket's handshake.
const (
	headerTimeout = 5 * time.Second
	idleTimeout   = 30 * time.Second
	writeTimeout  = 60 * time.Second
	headerSize    = 16 << 10
)

// apiPath is the WebSocket API's path (ARCH-100).
const apiPath = "/api"

// WebSocketServer serves a WebSocket handshake that web has accepted:
// transport's Server.
type WebSocketServer interface {
	// ServeWebSocket takes the handshake on /api, logged in by cred when
	// it is the web password's, else by a later login.
	ServeWebSocket(w http.ResponseWriter, r *http.Request, cred auth.Credential)
}

// Config is what the web serves.
type Config struct {
	// Store checks the web password (ARCH-109).
	Store *auth.Store
	// API serves the WebSocket on /api.
	API WebSocketServer
	// Certificate is the TLS certificate and its key (ARCH-110).
	Certificate tls.Certificate
	// WWW is the web root's directory (ARCH-100).
	WWW string
	// Pages holds the login's default pages, Overrides the card's pages
	// in their place (ARCH-109, REQ-APP-007).
	Pages, Overrides string
	// Board is the board's host name, whose .local name the redirect
	// names when a request names no host.
	Board string
	// HTTPSPort is the port the redirect names: none in the URL when it
	// is 443.
	HTTPSPort string
	// Proxies are the path prefixes passed to programs on the board's
	// loopback (ARCH-140).
	Proxies []Proxy
}

// Server is the web's HTTPS and its redirect.
type Server struct {
	config   Config
	root     *os.Root
	https    *http.Server
	redirect *http.Server
	caps     *connectionCaps
	proxies  []*proxy
}

// New returns the web server of config, its web root opened; an error
// when the root cannot be opened.
func New(config Config) (*Server, error) {
	// The web root, every file below it reached through it alone.
	root, err := os.OpenRoot(config.WWW)
	if err != nil {
		return nil, err
	}
	s := &Server{config: config, root: root,
		caps: newConnectionCaps(func(err error) { config.Store.LogRefusal("web connection", err) })}

	// The proxied prefixes' programs (ARCH-140).
	for _, p := range config.Proxies {
		s.proxies = append(s.proxies, s.newProxy(p))
	}

	// HTTPS, and port 80's redirect.
	s.https = newHTTPServer(http.HandlerFunc(s.serveHTTPS))
	s.https.TLSConfig = serverTLS(config.Certificate)
	s.redirect = newHTTPServer(http.HandlerFunc(s.serveRedirect))
	return s, nil
}

// serverTLS returns HTTPS's TLS with certificate: TLS 1.3 alone, X25519
// its key exchange, no session ticket (ARCH-110).
func serverTLS(certificate tls.Certificate) *tls.Config {
	return &tls.Config{
		Certificates:           []tls.Certificate{certificate},
		MinVersion:             tls.VersionTLS13,
		CurvePreferences:       []tls.CurveID{tls.X25519},
		SessionTicketsDisabled: true,
	}
}

// newHTTPServer returns an HTTP server of handler offering HTTP/1 alone
// (ARCH-096), with the bounds of a request before its handler runs. Its
// own errors (a TLS handshake refused, among them a TLS 1.2 client's) are
// logged at the debug level: they are a client's, and a browser's first
// visit to a self-signed certificate makes one.
func newHTTPServer(handler http.Handler) *http.Server {
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	return &http.Server{
		Handler:           handler,
		Protocols:         protocols,
		ReadHeaderTimeout: headerTimeout,
		IdleTimeout:       idleTimeout,
		MaxHeaderBytes:    headerSize,
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelDebug),
	}
}

// ServeHTTPS serves HTTPS on l, a listener of the TLS WebSocket's
// address, its connections under the caps, until Close; then it returns
// nil, else its error.
func (s *Server) ServeHTTPS(l net.Listener) error {
	return served(s.https.ServeTLS(s.caps.listen(l), "", ""))
}

// ServeRedirect serves port 80's redirect on l, its connections under the
// caps, until Close; then it returns nil, else its error.
func (s *Server) ServeRedirect(l net.Listener) error {
	return served(s.redirect.Serve(s.caps.listen(l)))
}

// served returns a server's end: nil when it was closed.
func served(err error) error {
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Close stops both servers: their listeners closed, the handlers under
// way given until ctx ends (the server's stop bounds it, ARCH-117), then
// every connection closed, but the WebSockets, which are transport's, and
// the proxied connections a program took over, which end with it; then the
// web root.
func (s *Server) Close(ctx context.Context) {
	for _, server := range []*http.Server{s.https, s.redirect} {
		server.Shutdown(ctx)
		server.Close()
	}
	s.root.Close()
}

// serveHTTPS serves a request on HTTPS: /api the WebSocket's handshake;
// every other path only after the web password's login: a proxied
// prefix its program's (ARCH-140), a path under /api never a file, the
// rest the web root's.
func (s *Server) serveHTTPS(w http.ResponseWriter, r *http.Request) {
	// Nothing a browser guesses a type for.
	w.Header().Set("X-Content-Type-Options", "nosniff")

	// The WebSocket API, which logs in on its own, with no write deadline
	// that a response before it on the connection left.
	rc := http.NewResponseController(w)
	if r.URL.Path == apiPath {
		rc.SetWriteDeadline(time.Time{})
		s.serveAPI(w, r)
		return
	}

	// A proxied prefix, its program's response bound by the program.
	if p := s.proxyOf(r.URL.Path); p != nil {
		s.serveProxy(w, r, p, rc)
		return
	}
	rc.SetWriteDeadline(time.Now().Add(writeTimeout))

	// Every other path after the login.
	if _, ok := s.login(w, r); !ok {
		return
	}
	if strings.HasPrefix(r.URL.Path, apiPath+"/") {
		s.page(w, http.StatusNotFound, 0)
		return
	}
	s.serveStatic(w, r)
}
