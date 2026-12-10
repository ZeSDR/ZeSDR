//
// pages.go: the login's pages, files with the card's overrides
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

// The login's pages are files, not code (ARCH-109, REQ-APP-007): a
// default for each in the container's root, replaced by a file of the
// same name in pages/ in the server's directory on the card, looked for at
// each reply, so that a page put there shows at once. A page is named
// after its status (401.html, 403.html, 404.html, 500.html, 502.html) but
// for the board without its web password, not-provisioned.html; where neither
// file is there, the reply is its status with one line of plain text. A
// page may hold one field, {{retry}}, the seconds to wait before the next
// try (empty when there are none), replaced by a fixed replacement: no
// template engine, which would keep every method of the binary. A page shows
// nothing of the board: it is shown before a login (ARCH-100).

package web

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// statusNotProvisioned is the status of the not provisioned page, which
// answers every page of a board without its web password.
const statusNotProvisioned = http.StatusServiceUnavailable

// notProvisionedPage is that page's file.
const notProvisionedPage = "not-provisioned.html"

// pageSize is a page's size at most: a longer file is no page.
const pageSize = 64 << 10

// fieldRetry is a page's field.
const fieldRetry = "{{retry}}"

// page answers status with its page, its field filled: retry in whole
// seconds when it is not 0.
func (s *Server) page(w http.ResponseWriter, status int, retry time.Duration) {
	// The page's file, the card's or the default; else one line of text.
	content, found := s.readPage(pageName(status))
	if !found {
		http.Error(w, http.StatusText(status), status)
		return
	}

	// Its field, a number or nothing, which needs no escape.
	wait := ""
	if retry > 0 {
		wait = strconv.Itoa(seconds(retry))
	}

	// The reply, never cached, so that a page replaced shows at once.
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	io.WriteString(w, strings.ReplaceAll(string(content), fieldRetry, wait))
}

// pageName returns the file of status's page.
func pageName(status int) string {
	if status == statusNotProvisioned {
		return notProvisionedPage
	}
	return fmt.Sprintf("%d.html", status)
}

// readPage returns the page name, the card's in place of the default, and
// whether there is one. A file that is there but cannot be taken is
// logged and passed over.
func (s *Server) readPage(name string) ([]byte, bool) {
	for _, dir := range []string{s.config.Overrides, s.config.Pages} {
		path := filepath.Join(dir, name)
		content, err := readPageFile(path)
		switch {
		case err == nil:
			return content, true
		case !errors.Is(err, fs.ErrNotExist):
			slog.Warn("web: a page passed over", "page", path, "error", err)
		}
	}
	return nil, false
}

// readPageFile returns the content of the page at path, refused when it
// is longer than pageSize.
func readPageFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	content, err := io.ReadAll(io.LimitReader(f, pageSize+1))
	if err == nil && len(content) > pageSize {
		err = fmt.Errorf("longer than %d bytes", pageSize)
	}
	return content, err
}
