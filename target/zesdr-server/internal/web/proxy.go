//
// proxy.go: the path prefixes the web passes to programs on the board's
// loopback (ARCH-140)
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
// A request whose path is a proxied prefix or lies below it is refused
// from another site's page and asks for the web password, as /api does
// (ARCH-109); then the standard library's reverse proxy passes it to the
// prefix's program: every method, its path and query as they came, its
// Host kept, X-Forwarded-For, -Host and -Proto set, its Authorization
// removed; a WebSocket's upgrade passes through. The program's response
// has no write deadline (ARCH-114), and lasts while the login's credential
// holds, checked every heartbeat (ARCH-109); a program that does not
// answer gives the login's page of 502 (ARCH-109's pages).

package web

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"zesdr-server/internal/auth"
	"zesdr-server/internal/config"
)

// statusProxyDown is the status of a proxied program that does not
// answer: its page is 502.html.
const statusProxyDown = http.StatusBadGateway

// proxyCheckEvery is how often a proxied request's credential is checked
// again, the heartbeat's period (ARCH-109, ARCH-107).
const proxyCheckEvery = config.HeartbeatIntervalMs * time.Millisecond

// Proxy is a path prefix and the program it is passed to: Prefix, a
// clean path such as /notebooks, and Target, the program's HOST:PORT on
// the board's loopback, as internal/config checked them.
type Proxy struct {
	Prefix string
	Target string
}

// proxy is a proxied prefix and its reverse proxy.
type proxy struct {
	prefix  string
	handler *httputil.ReverseProxy
}

// newProxy returns the reverse proxy of p: the request rewritten to the
// program, the credentials taken out, the 502 page when it does not
// answer.
func (s *Server) newProxy(p Proxy) *proxy {
	target := &url.URL{Scheme: "http", Host: p.Target}
	return &proxy{prefix: p.Prefix, handler: &httputil.ReverseProxy{
		// The program's address, the request's own Host, the forwarded
		// headers, no password.
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)
			r.Out.Host = r.In.Host
			r.SetXForwarded()
			r.Out.Header.Del("Authorization")
		},
		// No answer: the page, the cause at the debug level.
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			slog.Debug("web: a proxied program does not answer", "prefix", p.Prefix, "error", err)
			s.page(w, statusProxyDown, 0)
		},
		ErrorLog: slog.NewLogLogger(slog.Default().Handler(), slog.LevelDebug),
	}}
}

// proxyOf returns the proxied prefix that path is or lies below, nil for
// none.
func (s *Server) proxyOf(path string) *proxy {
	for _, p := range s.proxies {
		if path == p.prefix || strings.HasPrefix(path, p.prefix+"/") {
			return p
		}
	}
	return nil
}

// serveProxy passes r to p's program: refused from another site's page,
// then only after the web password's login; the response without a write
// deadline (ARCH-114, ARCH-140), ended once the login's credential is
// refused (ARCH-109).
func (s *Server) serveProxy(w http.ResponseWriter, r *http.Request, p *proxy, rc *http.ResponseController) {
	// The origin and the login, their pages within the write deadline.
	rc.SetWriteDeadline(time.Now().Add(writeTimeout))
	if s.foreign(w, r, "proxied origin") {
		return
	}
	cred, ok := s.login(w, r)
	if !ok {
		return
	}

	// The program's response, for as long as the credential holds.
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go watchCredential(ctx, cancel, cred)
	rc.SetWriteDeadline(time.Time{})
	p.handler.ServeHTTP(w, r.WithContext(ctx))
}

// watchCredential checks cred every proxyCheckEvery until ctx ends, and
// calls cancel once it is refused: a new password ends what the old one
// admitted (ARCH-109).
func watchCredential(ctx context.Context, cancel context.CancelFunc, cred auth.Credential) {
	ticker := time.NewTicker(proxyCheckEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if err := cred.Check(); err != nil {
			slog.Debug("web: a proxied request's credential refused", "error", err)
			cancel()
			return
		}
	}
}
