//
// static.go: the web root's static files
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

// The web root's static files (ARCH-100, REQ-APP-006), behind the login:
// read through an os.Root, which refuses a path that leaves the root, a
// link that leads out of it among them. A path is taken only as a plain
// one: no "." or ".." element, no empty one (an encoded ".." is decoded
// before, and refused the same). A path has one form: a directory's ends
// in a slash, and is served by its index.html, never listed, the form
// without the slash redirected to it (301, its query kept), so that the
// page's relative links resolve in it; a file's has no slash at its end,
// and with one is not found. A file is opened without waiting, so that a
// FIFO or a device cannot hold the request, and anything but a regular
// file is not found. A file's content type comes from its extension: a
// few that Go's own table lacks (the fonts), then Go's; never from its
// content. GET and HEAD alone, and a file is answered with its ranges and
// conditions by net/http.

package web

import (
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
)

// indexFile serves a directory.
const indexFile = "index.html"

// defaultType is the content type of a file whose extension is unknown.
const defaultType = "application/octet-stream"

// contentTypes are the content types that Go's own table, the one the
// container's root has (it holds no mime.types), lacks.
var contentTypes = map[string]string{
	".ico":   "image/x-icon",
	".otf":   "font/otf",
	".ttf":   "font/ttf",
	".txt":   "text/plain; charset=utf-8",
	".woff":  "font/woff",
	".woff2": "font/woff2",
}

// serveStatic answers r with a file of the web root, a redirect to a
// directory's form, or the page of a path not found, or of a method other
// than GET and HEAD.
func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request) {
	// GET and HEAD alone.
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		s.page(w, http.StatusMethodNotAllowed, 0)
		return
	}

	// The name below the root, and whether the path named a directory.
	name, directory, ok := rootName(r.URL.Path)
	var f *os.File
	var info fs.FileInfo
	if ok {
		f, info, ok = s.open(name)
	}
	if !ok {
		s.page(w, http.StatusNotFound, 0)
		return
	}
	defer func() { f.Close() }()

	// A directory: redirected to its form with the slash, else its
	// index.html; a file named as a directory: not found.
	switch {
	case info.IsDir() && !directory:
		target := r.URL.EscapedPath() + "/"
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusMovedPermanently)
		return
	case info.IsDir():
		f.Close()
		f, info, ok = s.open(path.Join(name, indexFile))
	case directory:
		ok = false
	}
	if !ok || !info.Mode().IsRegular() {
		s.page(w, http.StatusNotFound, 0)
		return
	}

	// Its content type, then its content.
	w.Header().Set("Content-Type", contentType(info.Name()))
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

// rootName returns the name below the root of the URL's path p, "." for
// the root itself, and whether p ends in a slash; false for a path of
// another form than a plain one.
func rootName(p string) (string, bool, bool) {
	directory := strings.HasSuffix(p, "/")
	name := strings.TrimSuffix(strings.TrimPrefix(p, "/"), "/")
	if name == "" {
		name = "."
	}
	return name, directory, fs.ValidPath(name)
}

// open opens name through the root without waiting (a FIFO or a device
// opens at once) and returns it with its information; false, nothing left
// open, when the root refuses it or it is neither a directory nor a
// regular file.
func (s *Server) open(name string) (*os.File, fs.FileInfo, bool) {
	f, err := s.root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, false
	}
	info, err := f.Stat()
	if err != nil || !(info.IsDir() || info.Mode().IsRegular()) {
		f.Close()
		return nil, nil, false
	}
	return f, info, true
}

// contentType returns the content type of the file name by its
// extension: contentTypes', else Go's, else defaultType.
func contentType(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if t, ok := contentTypes[ext]; ok {
		return t
	}
	if t := mime.TypeByExtension(ext); t != "" {
		return t
	}
	return defaultType
}
