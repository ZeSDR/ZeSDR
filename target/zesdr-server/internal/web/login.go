//
// login.go: the web password's Basic auth and the WebSocket's handshake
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

// The browser's login (ARCH-109): HTTP Basic auth over TLS, realm ZeSDR,
// by the card's web password alone, the user name ignored; auth checks
// it, with its growing delay. A card without a password asks for no
// login: every page is the not provisioned page. A refused password is
// answered 401 with the realm, so that the browser asks again, its page,
// and Retry-After: the delay a wrong password earned, on its own reply, or
// what is left of it. The WebSocket's handshake on
// /api is taken from the board's own origin, or from none (a program's):
// a browser sends Basic credentials with a request from any site. The
// password is never logged and never in a URL; auth logs a refusal
// without it, and an origin refused, through its log of refusals, at most
// a line a second, so that nobody floods the log.

package web

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"zesdr-server/internal/auth"
)

// The challenge's header: the realm, and UTF-8 as the password's
// encoding (RFC 7617).
const (
	authenticateHeader = "WWW-Authenticate"
	authenticateValue  = `Basic realm="ZeSDR", charset="UTF-8"`
	retryHeader        = "Retry-After"
	originHeader       = "Origin"
)

// login returns the credential of r's web password, or answers r and
// returns false: the not provisioned page when the card holds no
// password, else the challenge for credentials missing or refused.
func (s *Server) login(w http.ResponseWriter, r *http.Request) (auth.Credential, bool) {
	// No credentials: asked for, unless there is no password to give.
	_, password, given := r.BasicAuth()
	if !given {
		if s.config.Store.Provisioned() {
			s.challenge(w, 0)
		} else {
			s.page(w, statusNotProvisioned, 0)
		}
		return auth.Credential{}, false
	}

	// The password checked, the user name ignored.
	remote, _ := netip.ParseAddrPort(r.RemoteAddr)
	cred, err := s.config.Store.CheckPassword(remote.Addr(), password)
	if err == nil {
		return cred, true
	}

	// Refused: by its cause.
	var retry *auth.RetryError
	switch {
	case errors.Is(err, auth.ErrNotProvisioned):
		s.page(w, statusNotProvisioned, 0)
	case errors.As(err, &retry):
		s.challenge(w, retry.After)
	case errors.Is(err, auth.ErrUnauthenticated):
		s.challenge(w, 0)
	default:
		slog.Error("web: the web password could not be checked", "error", err)
		s.page(w, http.StatusInternalServerError, 0)
	}
	return auth.Credential{}, false
}

// challenge answers 401 with the realm and its page; with Retry-After,
// in whole seconds rounded up, when after is not 0.
func (s *Server) challenge(w http.ResponseWriter, after time.Duration) {
	w.Header().Set(authenticateHeader, authenticateValue)
	if after > 0 {
		w.Header().Set(retryHeader, strconv.Itoa(seconds(after)))
	}
	s.page(w, http.StatusUnauthorized, after)
}

// seconds returns d in whole seconds, rounded up.
func seconds(d time.Duration) int {
	return int((d + time.Second - 1) / time.Second)
}

// foreign answers r with the page of a request from another site's page,
// and returns true, when its Origin is neither the board's own (https://
// and the request's Host) nor absent, a program's (ARCH-109); the refusal
// is logged as what.
func (s *Server) foreign(w http.ResponseWriter, r *http.Request, what string) bool {
	origin := r.Header.Get(originHeader)
	if origin == "" || strings.EqualFold(origin, httpsScheme+r.Host) {
		return false
	}
	s.config.Store.LogRefusal(what, fmt.Errorf("%q from %s", origin, r.RemoteAddr))
	s.page(w, http.StatusForbidden, 0)
	return true
}

// serveAPI takes the WebSocket's handshake on /api: refused with 403
// from another origin than the board's own, https:// and the request's
// host; logged in by the web password when it carries Basic credentials,
// which must hold; else handed on for a key's or a token's login.
func (s *Server) serveAPI(w http.ResponseWriter, r *http.Request) {
	// The origin: the board's own, or none, a program's.
	if s.foreign(w, r, "WebSocket origin") {
		return
	}

	// The web password, when the handshake carries it.
	var cred auth.Credential
	if _, _, given := r.BasicAuth(); given {
		var ok bool
		if cred, ok = s.login(w, r); !ok {
			return
		}
	}
	s.config.API.ServeWebSocket(w, r, cred)
}
