//
// redirect.go: port 80's redirect to HTTPS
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

// Port 80 gives access to nothing (ARCH-100): it answers every request,
// whatever its method, with a 301 to the same host, path and query on
// https://, with no body and nothing else. It is there only for a browser
// that typed the board's bare name. No reply carries HSTS, which would
// keep a browser from ever accepting the self-signed certificate
// (ARCH-110). A request that names no host (HTTP/1.0's) is sent to the
// board's .local name.

package web

import (
	"net"
	"net/http"
	"strings"
	"time"
)

// The redirect's target: its scheme, the port it leaves out, and the
// suffix of the board's own name.
const (
	httpsScheme = "https://"
	httpsPort   = "443"
	localSuffix = ".local"
)

// serveRedirect answers r with the 301 to its URL on HTTPS, written
// within writeTimeout.
func (s *Server) serveRedirect(w http.ResponseWriter, r *http.Request) {
	http.NewResponseController(w).SetWriteDeadline(time.Now().Add(writeTimeout))
	w.Header().Set("Location", s.target(r))
	w.WriteHeader(http.StatusMovedPermanently)
}

// target returns r's URL on HTTPS: its host without the port it named,
// with HTTPSPort unless that is 443, its path, "/" for one that is no
// path (OPTIONS *), and its query.
func (s *Server) target(r *http.Request) string {
	// The host, without its port and an IPv6 address's brackets.
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "" {
		host = s.config.Board + localSuffix
	}

	// With HTTPS's port, or none for 443.
	switch {
	case s.config.HTTPSPort != httpsPort:
		host = net.JoinHostPort(host, s.config.HTTPSPort)
	case strings.Contains(host, ":"):
		host = "[" + host + "]"
	}

	// The path and the query.
	p := r.URL.EscapedPath()
	if !strings.HasPrefix(p, "/") {
		p = "/"
	}
	if r.URL.RawQuery != "" {
		p += "?" + r.URL.RawQuery
	}
	return httpsScheme + host + p
}
