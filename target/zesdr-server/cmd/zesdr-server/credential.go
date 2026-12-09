//
// credential.go: the four credential calls of the image's zesdr-credential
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

// Called as zesdr, the link in its container's root, the board's binary
// makes the four calls of the image's zesdr-credential and nothing else
// (ARCH-096, ARCH-113): token mint --expires D, password set (the password
// on standard input), key add (a key's OpenSSH line on standard input) and
// clock reset. Each is one request of kind KIND_LOCAL on the server's Unix
// socket, its address taken in the client's order (--device, ZESDR_ADDRESS,
// the default; ARCH-101) and refused unless it is a Unix socket's path, as
// credentials are made there alone (ARCH-103). Its reply is printed on
// standard output as the command line's JSON line, a failure with its res;
// what a person reads goes to standard error. The words are checked before
// anything is sent: a refused word changes nothing. The password and the key's
// line are read from a file or a pipe: a terminal on standard input is
// refused, as it would show the password and wait for its end. A call ends
// after credentialTimeout, or at SIGINT or SIGTERM, naming what it waited for.

package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"zesdr-server/api"
	"zesdr-server/internal/config"
	"zesdr-server/internal/control"
	"zesdr-server/internal/transport"
)

// The credential calls' bounds: D's digits at most, as the wrapper takes
// them (ARCH-113), and a line's bytes at most on standard input, far beyond
// a password that is typed or an Ed25519 key's OpenSSH line.
const (
	expiryDigits = 5
	lineSize     = 1024
)

// credentialTimeout is the longest a call waits for its reply, clock
// reset's round of the clock among them (internal/clock).
const credentialTimeout = 2 * time.Minute

// expiryUnits are the seconds of D's units: minutes, hours, days.
var expiryUnits = map[byte]uint64{'m': 60, 'h': 3600, 'd': 86400}

// credentialUsage is the calls' usage line.
const credentialUsage = "usage: zesdr [-d|--device ADDRESS] token mint --expires D | password set | key add | clock reset"

// credentialCalls makes the call that args name and returns the exit
// status: 0 when the server took it, statusFailed for a failure (the
// server's answer, a connection that fails), statusUsage for words it
// does not take.
//
// args: the words after the program's name; env: the environment's
// lookup; stdin: where password set reads the password; stdout: the
// reply's JSON line; stderr: what a person reads.
func credentialCalls(args []string, env config.Environment, stdin io.Reader, stdout, stderr io.Writer) int {
	// The options: --version, and --device (ARCH-101).
	flags := flag.NewFlagSet(cliName, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	showVersion := flags.Bool("version", false, "print the name and the version, and end")
	board := config.NewClientFlags(flags)
	if err := flags.Parse(args); err != nil {
		return refused(stderr, err)
	}
	if *showVersion {
		if flags.NArg() != 0 {
			return refused(stderr, errors.New("--version takes no words"))
		}
		fmt.Fprintln(stdout, cliName, version)
		return 0
	}

	// The request, from the words, and the server's Unix socket.
	m, err := credentialRequest(flags.Args(), stdin)
	if err != nil {
		return refused(stderr, err)
	}
	address, err := board.Resolve(env)
	if err != nil {
		return refused(stderr, err)
	}
	if !address.IsUnix() {
		return failed(stderr, fmt.Errorf("%s (%s) is no Unix socket: credentials are made on the board's alone",
			address.Value, address.Origin()))
	}

	// The call.
	r, err := callServer(address, m, credentialTimeout)
	if err != nil {
		return failed(stderr, err)
	}

	// The reply's JSON line, written whole; a failure's status.
	line, err := jsonLine(m, r)
	if err != nil {
		return failed(stderr, err)
	}
	if _, err := fmt.Fprintf(stdout, "%s\n", line); err != nil {
		return failed(stderr, fmt.Errorf("the reply to %s not written: %w", requestField(m).Name(), err))
	}
	if r.GetError() != nil {
		return statusFailed
	}
	return 0
}

// callServer makes the request m on the Unix socket at address and
// returns its response. The wait ends after within, or at SIGINT or
// SIGTERM, with an error that names the request.
func callServer(address config.Address, m *api.ClientMessage, within time.Duration) (*api.Response, error) {
	// The time-out and the signals.
	ctx, cancel := context.WithTimeout(context.Background(), within)
	defer cancel()
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	// The connection and the call.
	client, err := transport.DialUnix(address.Value)
	if err != nil {
		return nil, address.ConnectError(err)
	}
	defer client.Close()
	r, err := client.Call(ctx, m)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return nil, fmt.Errorf("no reply to %s within %v", requestField(m).Name(), within)
	case err != nil:
		return nil, fmt.Errorf("%s: %w", requestField(m).Name(), err)
	}
	return r, nil
}

// refused writes err and the usage line to w and returns statusUsage.
func refused(w io.Writer, err error) int {
	fmt.Fprintf(w, "%s: %v\n%s\n", cliName, err, credentialUsage)
	return statusUsage
}

// failed writes err to w and returns statusFailed.
func failed(w io.Writer, err error) int {
	fmt.Fprintf(w, "%s: %v\n", cliName, err)
	return statusFailed
}

// credentialRequest returns the request that words name, word for word:
// token mint --expires D, password set (the password read from stdin), key
// add (the key's line read from stdin) or clock reset; an error for any
// other words.
func credentialRequest(words []string, stdin io.Reader) (*api.ClientMessage, error) {
	switch {
	case len(words) == 4 && words[0] == "token" && words[1] == "mint" && words[2] == "--expires":
		lifetime, err := parseExpiry(words[3])
		if err != nil {
			return nil, err
		}
		return &api.ClientMessage{Request: &api.ClientMessage_TokenMint{
			TokenMint: &api.TokenMintRequest{LifetimeS: lifetime}}}, nil
	case len(words) == 2 && words[0] == "password" && words[1] == "set":
		password, err := readLine(stdin, "password")
		if err != nil {
			return nil, err
		}
		return &api.ClientMessage{Request: &api.ClientMessage_PasswordSet{
			PasswordSet: &api.PasswordSetRequest{Password: password}}}, nil
	case len(words) == 2 && words[0] == "key" && words[1] == "add":
		key, err := readLine(stdin, "key")
		if err != nil {
			return nil, err
		}
		return &api.ClientMessage{Request: &api.ClientMessage_KeyAdd{KeyAdd: &api.KeyAddRequest{Key: key}}}, nil
	case len(words) == 2 && words[0] == "clock" && words[1] == "reset":
		return &api.ClientMessage{Request: &api.ClientMessage_ClockReset{ClockReset: &api.ClockResetRequest{}}}, nil
	}
	return nil, fmt.Errorf("words it does not take: %q", words)
}

// parseExpiry returns the seconds of a token's lifetime D: 1 to
// expiryDigits digits and one of m, h, d, nothing else; a lifetime beyond
// the request's 32 bits is refused. Its range is the server's to bound.
func parseExpiry(d string) (uint32, error) {
	// The count and its unit.
	if d == "" {
		return 0, errors.New("an empty --expires")
	}
	count, unit := d[:len(d)-1], d[len(d)-1]
	seconds, known := expiryUnits[unit]
	if !known || count == "" || len(count) > expiryDigits || strings.Trim(count, "0123456789") != "" {
		return 0, fmt.Errorf("--expires %q: 1 to %d digits and m, h or d", d, expiryDigits)
	}

	// The seconds, in 32 bits.
	n, err := strconv.ParseUint(count, 10, 32)
	if err != nil {
		return 0, err
	}
	if n*seconds > math.MaxUint32 {
		return 0, fmt.Errorf("--expires %q: longer than a token can be", d)
	}
	return uint32(n * seconds), nil
}

// readLine returns the one line on stdin, a password or a key's line as
// what names it, at most lineSize bytes, without its end of line; a
// terminal on stdin, an empty line, a second line and a longer one are
// refused. The server checks what the line holds.
func readLine(stdin io.Reader, what string) (string, error) {
	// A file or a pipe, not a terminal.
	if f, ok := stdin.(*os.File); ok && isTerminal(f) {
		return "", fmt.Errorf("a terminal on standard input: give the %s from a file or a pipe", what)
	}

	// The bytes, no more than the bound.
	data, err := io.ReadAll(io.LimitReader(stdin, lineSize+1))
	if err != nil {
		return "", err
	}
	if len(data) > lineSize {
		return "", fmt.Errorf("a %s longer than %d bytes", what, lineSize)
	}

	// One line, not empty.
	line := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
	switch {
	case strings.ContainsAny(line, "\r\n"):
		return "", fmt.Errorf("a %s of more than one line", what)
	case line == "":
		return "", fmt.Errorf("an empty %s on standard input", what)
	}
	return line, nil
}

// isTerminal reports whether f is a terminal: whether it has a terminal's
// settings.
func isTerminal(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	return err == nil
}

// requestField returns the field of m's request in the envelope's oneof,
// nil for a message without one.
func requestField(m *api.ClientMessage) protoreflect.FieldDescriptor {
	request := m.ProtoReflect()
	return request.WhichOneof(request.Descriptor().Oneofs().ByName(control.RequestOneof))
}

// jsonLine returns the command line's JSON line of the response r to m:
// res 0, cmd (m's request's command option, ARCH-102) and the reply's
// fields by their names, each written, a number as a JSON number and bytes
// as lower-case hex; a failure's res, cmd and error, its reason.
func jsonLine(m *api.ClientMessage, r *api.Response) ([]byte, error) {
	// The command.
	field := requestField(m)
	if field == nil {
		return nil, errors.New("a message without a request")
	}
	command := proto.GetExtension(field.Options(), api.E_Command).(string)

	// A failure.
	if e := r.GetError(); e != nil {
		return object([]string{"res", "cmd", "error"}, []any{e.GetRes(), command, e.GetReason()})
	}

	// The reply's fields, in their order.
	response := r.ProtoReflect()
	which := response.WhichOneof(response.Descriptor().Oneofs().ByName(control.ReplyOneof))
	if which == nil {
		return nil, errors.New("a response without a reply")
	}
	reply := response.Get(which).Message()
	keys, values := []string{"res", "cmd"}, []any{0, command}
	fields := reply.Descriptor().Fields()
	for i := range fields.Len() {
		value, err := scalar(fields.Get(i), reply.Get(fields.Get(i)))
		if err != nil {
			return nil, err
		}
		keys, values = append(keys, string(fields.Get(i).Name())), append(values, value)
	}
	return object(keys, values)
}

// scalar returns a reply field's value for JSON: a bool, a string, a
// number, or bytes as lower-case hex; an error for a field of any other
// kind, which no credential call's reply has.
func scalar(field protoreflect.FieldDescriptor, v protoreflect.Value) (any, error) {
	if field.IsList() || field.IsMap() {
		return nil, fmt.Errorf("the reply's %s is no single value", field.Name())
	}
	switch field.Kind() {
	case protoreflect.BoolKind:
		return v.Bool(), nil
	case protoreflect.StringKind:
		return v.String(), nil
	case protoreflect.Int32Kind, protoreflect.Sint32Kind, protoreflect.Sfixed32Kind,
		protoreflect.Int64Kind, protoreflect.Sint64Kind, protoreflect.Sfixed64Kind:
		return v.Int(), nil
	case protoreflect.Uint32Kind, protoreflect.Fixed32Kind, protoreflect.Uint64Kind, protoreflect.Fixed64Kind:
		return v.Uint(), nil
	case protoreflect.BytesKind:
		return hex.EncodeToString(v.Bytes()), nil
	}
	return nil, fmt.Errorf("the reply's %s is of kind %v", field.Name(), field.Kind())
}

// object returns the JSON object of keys and their values, in that order
// and without spaces, as the command line's JSON line has it.
func object(keys []string, values []any) ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, key := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		k, err := json.Marshal(key)
		if err != nil {
			return nil, err
		}
		v, err := json.Marshal(values[i])
		if err != nil {
			return nil, err
		}
		b.Write(k)
		b.WriteByte(':')
		b.Write(v)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}
