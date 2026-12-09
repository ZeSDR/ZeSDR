//
// main.go: the board's entry point, the server or its credential calls by
// its name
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

// The board's binary is the server alone, by the name it is called under
// (ARCH-096): zesdr-server, the server; zesdr, the link through which the
// image's zesdr-credential makes its four credential calls
// (credential.go). --version prints the name and the version under
// either, touching no device. Only the server locks its memory in RAM
// (server.go, ARCH-117): the credential calls and --version start none,
// and nothing of the radio waits for their end.

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"zesdr-server/internal/config"
)

// version is the program's version, set by the build
// (-ldflags -X main.version=...): the checkout's tag and the commits since.
var version = "unknown"

// cliName is the name the program makes its credential calls under
// (ARCH-096).
const cliName = "zesdr"

// The exit statuses: a failed start or call, and a command line it does
// not take.
const (
	statusFailed = 1
	statusUsage  = 2
)

// main makes the credential calls when it is called as zesdr; else it
// prints the version for --version, or is the server until SIGTERM or
// SIGINT. The options are read before the
// hardware but judged after it, so that every start of the server holds
// the chip in reset first (ARCH-108).
func main() {
	// The credential calls, under their name (ARCH-096).
	name := filepath.Base(os.Args[0])
	if name == cliName {
		os.Exit(credentialCalls(os.Args[1:], os.LookupEnv, os.Stdin, os.Stdout, os.Stderr))
	}

	// The options: --version, and the server's (ARCH-101); their errors
	// kept for later.
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	showVersion := flags.Bool("version", false, "print the name and the version, and end")
	server := config.NewServerFlags(flags)
	parsed := flags.Parse(os.Args[1:])
	if parsed == nil && flags.NArg() != 0 {
		parsed = fmt.Errorf("an argument the server does not take: %q", flags.Arg(0))
	}

	// The version, or the usage.
	switch {
	case parsed == nil && *showVersion:
		fmt.Println(name, version)
		return
	case errors.Is(parsed, flag.ErrHelp):
		usage(flags, parsed)
	}

	// The server.
	if err := serve(server, parsed); err != nil {
		var refused usageError
		if errors.As(err, &refused) {
			usage(flags, err)
		}
		slog.Error("zesdr-server: the start failed", "error", err)
		os.Exit(statusFailed)
	}
}

// usage writes err and the usage to standard error, and ends with
// statusUsage.
func usage(flags *flag.FlagSet, err error) {
	flags.SetOutput(os.Stderr)
	fmt.Fprintf(os.Stderr, "%s: %v\n", flags.Name(), err)
	flags.Usage()
	os.Exit(statusUsage)
}
