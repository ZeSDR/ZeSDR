//
// doc.go: the package documentation of the web server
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

// Package web is the radio server's web side (ARCH-100, ARCH-109,
// ARCH-110): HTTPS on port 443, the redirect on port 80, both over HTTP/1
// alone (ARCH-096).
//
// HTTPS is TLS 1.3 alone, X25519 its key exchange, with the self-signed ECDSA
// P-256 certificate that auth keeps in the board's store. On it, /api is the
// WebSocket API, its handshake taken here (the origin, the web password) and
// served by transport; a proxied prefix (ARCH-140) and the paths below it
// are passed to its program on the board's loopback (proxy.go), behind the
// origin's check and the web password's Basic auth; every other path is the
// web root's static files, behind the web password's Basic auth: through an
// os.Root, so that no path leaves the root and no link leads out of it, a
// directory never listed but for its index.html, a path in one form alone,
// only a regular file opened, nothing executed, each file with its content
// type. No path under /api is ever a
// file. Every connection, HTTPS and port 80 together, is counted per address
// and in all, and bounded in its handshake, its idle time and a response's
// write, a proxied program's response but (ARCH-114). The login's pages (a
// login refused, a page not found, a proxied program that does not answer, a
// board without its web password) are files: a default in the container's
// root, replaced by a file of the same name on the card, read at each request
// (REQ-APP-007). No reply carries HSTS (ARCH-110). Port 80 answers every
// request with a 301 to the same host, path and query on https:// and serves
// nothing else.
//
// Its interface: Server, made by New from a Config, which serves HTTPS
// (ServeHTTPS) and the redirect (ServeRedirect) on the listeners it is
// given, and stops them (Close), the handlers under way given their time.
//
// Its goroutines are net/http's, one per connection. It uses
// internal/config, internal/auth and internal/transport of the module,
// and api.
package web
