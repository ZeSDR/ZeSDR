//
// address.go: where the server binds and where a client connects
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

// The three sources of an address, in one order for both sides (ARCH-101):
// the command line, the environment, the defaults. An address is a Unix
// socket's path when it has a /, else HOST:PORT of the TLS WebSocket, or a
// bare HOST, which means port 443, the default's. The server's time servers
// come the same way, a list separated by commas (ZESDR_NTP, ARCH-112). A value
// that does not parse is refused here, at start, naming the option or the
// variable it came from, so that no listener or dial meets it.

package config

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// The options' names, as the command line spells them without the dashes.
const (
	OptionListen      = "listen"
	OptionDevice      = "device"
	OptionDeviceShort = "d"
	OptionNTP         = "ntp"
	OptionWWW         = "www"
	OptionProxy       = "proxy"
)

// proxyReserved is the web's WebSocket API (ARCH-100): no proxied prefix
// is it or lies below it.
const proxyReserved = "/api"

// proxyCharacters are a prefix's characters: none that a URL's path
// escapes, as a prefix is matched with the path unescaped.
const proxyCharacters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~/"

// The web root (ARCH-100): the directory in the container's root, or one
// named by --www or WWWVariable in its place. The login's default pages
// beside it, replaced by files of the same name in Paths.Pages
// (ARCH-109).
const (
	WWWVariable  = "ZESDR_WWW"
	DefaultWWW   = "/usr/share/zesdr-server/www"
	DefaultPages = "/usr/share/zesdr-server/pages"
)

// hostNameCharacters are the characters of a host's name.
const hostNameCharacters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-."

// unixPathSize is the room for a Unix socket's path in sockaddr_un's
// sun_path, its closing zero byte included (Linux's 108).
const unixPathSize = 108

// Source says where an address was taken from.
type Source int

// The sources, in the order in which they are asked (ARCH-101).
const (
	FromOption Source = iota
	FromEnvironment
	FromDefault
)

// Address is one place where the server binds or a client connects: a Unix
// socket's path, or HOST:PORT of a TLS listener, with where it came from.
// A bare host given for the TLS WebSocket is held here with its port, 443.
type Address struct {
	// Value is the path or HOST:PORT.
	Value string
	// Source is where Value was taken from.
	Source Source
	// Name is the option ("--device") or the variable ("ZESDR_ADDRESS")
	// that gave Value; empty for a default.
	Name string
}

// Environment looks a variable up, as os.LookupEnv does: its value and
// whether it is set.
type Environment func(name string) (string, bool)

// IsUnix reports whether the address is a Unix socket's path, which is
// what an address with a / is (ARCH-101).
func (a Address) IsUnix() bool {
	return strings.Contains(a.Value, "/")
}

// Origin names where the address came from, for a person: "the option
// --device", "the environment's ZESDR_ADDRESS" or "the default".
func (a Address) Origin() string {
	switch a.Source {
	case FromOption:
		return "the option " + a.Name
	case FromEnvironment:
		return "the environment's " + a.Name
	default:
		return "the default"
	}
}

// ConnectError is a client's error when it cannot reach the address: it
// names the address, its source and the two ways to give another
// (ARCH-101), and wraps err.
func (a Address) ConnectError(err error) error {
	return fmt.Errorf("cannot connect to %s (%s): %w; give another with --%s ADDRESS or %s",
		a.Value, a.Origin(), err, OptionDevice, AddressVariable)
}

// parse checks that value is an address of the kinds allowed and returns
// it with its source: a Unix socket's path, HOST:PORT of the TLS
// WebSocket, or a bare HOST, returned as HOST:443. A refusal names the
// option or the variable, and the forms it takes.
//
// value: the text given; source and name: where it came from.
func parse(value string, source Source, name string) (Address, error) {
	a := Address{Value: value, Source: source, Name: name}
	const forms = "a Unix socket's path, HOST:PORT or HOST"

	// A path: short enough to bind.
	if a.IsUnix() {
		if len(value) >= unixPathSize || strings.ContainsRune(value, 0) {
			return a, fmt.Errorf("%s: %q is too long for a Unix socket's path (%d bytes at most)",
				name, value, unixPathSize-1)
		}
		return a, nil
	}

	// A bare host of the TLS WebSocket, a name or an address, IPv6's with or
	// without its brackets: port 443, the default address's.
	if host, ok := bareHost(value); ok {
		a.Value = net.JoinHostPort(host, defaultPort())
		return a, nil
	}

	// HOST:PORT, the host an address or a name, or empty, every address of
	// the machine for a server; the port a number from 1 to 65535.
	host, port, err := net.SplitHostPort(value)
	if err != nil {
		return a, fmt.Errorf("%s: %q is not %s: %w", name, value, forms, err)
	}
	if host != "" && !isHost(host) {
		return a, fmt.Errorf("%s: %q is not %s: no host's name or address", name, value, forms)
	}
	if !isPort(port) {
		return a, fmt.Errorf("%s: %q has no port from 1 to 65535", name, value)
	}
	return a, nil
}

// bareHost returns value as a host without a port, its IPv6 brackets
// removed, and whether it is one: a name or an IPv4 address, which hold no
// colon, or an IPv6 address alone, with both its brackets or neither.
func bareHost(value string) (string, bool) {
	// A name or an IPv4 address.
	if !strings.Contains(value, ":") {
		return value, isHost(value)
	}

	// An IPv6 address, its brackets paired.
	host := value
	if strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]") {
		host = value[1 : len(value)-1]
	}
	address, err := netip.ParseAddr(host)
	return host, err == nil && address.Is6()
}

// isHost reports whether host is an IP address or a host's name: letters,
// digits, '-' and '.', and nothing else.
func isHost(host string) bool {
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	return host != "" && strings.Trim(host, hostNameCharacters) == ""
}

// defaultPort returns the TLS WebSocket's port, the client's default
// address's: the port a bare host means.
func defaultPort() string {
	_, port, _ := net.SplitHostPort(DefaultAddress)
	return port
}

// lookup returns the variable's value from env when it is set and not
// empty: an empty variable counts as one that is not set.
func lookup(env Environment, name string) (string, bool) {
	value, ok := env(name)
	return value, ok && value != ""
}

// listFlag is a repeatable option's values, for flag.Var.
type listFlag []string

// String returns the values joined by commas, as flag's help shows them.
func (l *listFlag) String() string {
	return strings.Join(*l, ",")
}

// Set appends one more value; an empty one is refused.
func (l *listFlag) Set(value string) error {
	if value == "" {
		return errors.New("empty address")
	}
	*l = append(*l, value)
	return nil
}

// Server is where the server binds.
type Server struct {
	// Listen holds the Unix socket's path and the TLS WebSocket's HOST:PORT,
	// or what the options or the environment give in their place.
	Listen []Address
	// NTP holds the time servers to ask, each HOST or HOST:PORT, in their
	// order; none when neither the option nor the variable names one.
	NTP []string
	// WWW is the web root's directory (ARCH-100).
	WWW string
	// Proxies are the path prefixes passed to programs on the board's
	// loopback, in the options' order (ARCH-140).
	Proxies []Proxy
}

// Proxy is a path prefix of port 443 passed to a program on the board's
// loopback (ARCH-140): Prefix, a clean path such as /notebooks, and
// Target, the program's HOST:PORT, its host a loopback address.
type Proxy struct {
	Prefix string
	Target string
}

// ServerFlags is the server's options on its command line.
type ServerFlags struct {
	listen listFlag
	ntp    string
	www    string
	proxy  listFlag
}

// NewServerFlags declares the server's options, --listen ADDRESS
// (repeatable), --ntp SERVER[,SERVER...], --www DIRECTORY and --proxy
// PREFIX=HOST:PORT (repeatable), on fs.
func NewServerFlags(fs *flag.FlagSet) *ServerFlags {
	f := &ServerFlags{}
	fs.Var(&f.listen, OptionListen, fmt.Sprintf(
		"bind ADDRESS, a Unix socket's path, or HOST:PORT or HOST (port 443) of the TLS WebSocket; repeatable (default %s and %s, or %s)",
		DefaultSocket, DefaultServerAddress, AddressVariable))
	fs.StringVar(&f.ntp, OptionNTP, "", fmt.Sprintf(
		"ask the time servers SERVER[,SERVER...], each HOST or HOST:PORT (default %s, else %s)", NtpVariable, DefaultNtpServer))
	fs.StringVar(&f.www, OptionWWW, "", fmt.Sprintf(
		"serve the web root from DIRECTORY (default %s, or %s)", DefaultWWW, WWWVariable))
	fs.Var(&f.proxy, OptionProxy,
		"pass PREFIX of port 443, after the web password, to a program at HOST:PORT on the board's loopback, as PREFIX=HOST:PORT; repeatable (default none)")
	return f
}

// Resolve returns where the server binds, each address from the first of its
// sources that is set (ARCH-101): the options; else ZESDR_ADDRESS in place of
// the default of its kind, the other kind's default kept; else the defaults.
// The time servers: the option, else ZESDR_NTP, else pool.ntp.org; the web
// root: the option, else ZESDR_WWW, else its default; the proxied
// prefixes: the options alone. A value that does not parse is refused,
// naming its option or variable.
func (f *ServerFlags) Resolve(env Environment) (Server, error) {
	var s Server

	// The listeners: the options, all of them, in their order.
	for _, value := range f.listen {
		a, err := parse(value, FromOption, "--"+OptionListen)
		if err != nil {
			return s, err
		}
		s.Listen = append(s.Listen, a)
	}

	// Else the defaults, the variable's address in place of its kind's.
	if len(s.Listen) == 0 {
		unix := Address{Value: DefaultSocket, Source: FromDefault}
		tls := Address{Value: DefaultServerAddress, Source: FromDefault}
		if value, ok := lookup(env, AddressVariable); ok {
			a, err := parse(value, FromEnvironment, AddressVariable)
			if err != nil {
				return s, err
			}
			if a.IsUnix() {
				unix = a
			} else {
				tls = a
			}
		}
		s.Listen = []Address{unix, tls}
	}

	// The time servers: the option, the variable, the default (ARCH-112).
	var err error
	switch value, ok := lookup(env, NtpVariable); {
	case f.ntp != "":
		s.NTP, err = parseServers(f.ntp, "--"+OptionNTP)
	case ok:
		s.NTP, err = parseServers(value, NtpVariable)
	default:
		s.NTP = []string{DefaultNtpServer}
	}
	if err != nil {
		return s, err
	}

	// The web root: the option, the variable, the default (ARCH-100); a
	// path that is not absolute is refused, as the server's directory is
	// its container's root.
	switch value, ok := lookup(env, WWWVariable); {
	case f.www != "":
		s.WWW, err = absolute(f.www, "--"+OptionWWW)
	case ok:
		s.WWW, err = absolute(value, WWWVariable)
	default:
		s.WWW = DefaultWWW
	}
	if err != nil {
		return s, err
	}

	// The proxied prefixes, each once (ARCH-140).
	for _, value := range f.proxy {
		p, err := parseProxy(value)
		if err != nil {
			return s, err
		}
		for _, q := range s.Proxies {
			if q.Prefix == p.Prefix || strings.HasPrefix(q.Prefix, p.Prefix+"/") || strings.HasPrefix(p.Prefix, q.Prefix+"/") {
				return s, fmt.Errorf("--%s: %s is given twice, or lies below or above %s", OptionProxy, p.Prefix, q.Prefix)
			}
		}
		s.Proxies = append(s.Proxies, p)
	}
	return s, nil
}

// parseProxy returns the proxy of value, PREFIX=HOST:PORT: the prefix a
// clean path of its own, neither / nor the API's or below it; the host a
// loopback address, the port 1 to 65535 (ARCH-140). Refused otherwise,
// naming --proxy and the form it takes.
func parseProxy(value string) (Proxy, error) {
	// The prefix.
	prefix, target, found := strings.Cut(value, "=")
	if !found {
		return Proxy{}, fmt.Errorf("--%s: %q is not PREFIX=HOST:PORT", OptionProxy, value)
	}
	if !strings.HasPrefix(prefix, "/") || prefix == "/" || path.Clean(prefix) != prefix ||
		strings.Trim(prefix, proxyCharacters) != "" ||
		prefix == proxyReserved || strings.HasPrefix(prefix, proxyReserved+"/") {
		return Proxy{}, fmt.Errorf("--%s: %q is no prefix of its own, a clean path such as /notebooks, "+
			"neither / nor %s or below it", OptionProxy, prefix, proxyReserved)
	}

	// The target, on the loopback alone.
	host, port, err := net.SplitHostPort(target)
	if err == nil {
		var address netip.Addr
		var n int
		address, err = netip.ParseAddr(host)
		if err == nil {
			n, err = strconv.Atoi(port)
		}
		if err == nil && address.IsLoopback() && n >= 1 && n <= 65535 {
			return Proxy{Prefix: prefix, Target: net.JoinHostPort(address.String(), strconv.Itoa(n))}, nil
		}
	}
	return Proxy{}, fmt.Errorf("--%s: %q is no HOST:PORT on the board's loopback, such as 127.0.0.1:2718",
		OptionProxy, target)
}

// absolute returns path, refused unless it is absolute, naming the option
// or variable that gave it.
func absolute(path, name string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("%s: %q is no absolute path", name, path)
	}
	return filepath.Clean(path), nil
}

// parseServers returns the time servers of value, a list separated by
// commas, each HOST or HOST:PORT; an empty item, or one of another form,
// is refused, naming the option or variable that gave it.
func parseServers(value, name string) ([]string, error) {
	servers := strings.Split(value, ",")
	for _, server := range servers {
		// A bare host, then HOST:PORT.
		if _, ok := bareHost(server); ok {
			continue
		}
		if host, port, err := net.SplitHostPort(server); err != nil || !isHost(host) || !isPort(port) {
			return nil, fmt.Errorf("%s: %q is no time server, HOST or HOST:PORT, in a list separated by commas",
				name, server)
		}
	}
	return servers, nil
}

// isPort reports whether port is a port's number, 1 to 65535.
func isPort(port string) bool {
	n, err := strconv.ParseUint(port, 10, 16)
	return err == nil && n != 0
}

// ClientFlags is the client's option on its command line.
type ClientFlags struct {
	device string
}

// NewClientFlags declares the client's option, -d or --device ADDRESS, on
// fs.
func NewClientFlags(fs *flag.FlagSet) *ClientFlags {
	f := &ClientFlags{}
	fs.StringVar(&f.device, OptionDeviceShort, "", "the same as --"+OptionDevice)
	fs.StringVar(&f.device, OptionDevice, "", fmt.Sprintf(
		"connect to ADDRESS, a Unix socket's path, or HOST:PORT or HOST (port 443) of the board (default %s where it exists, else %s, or %s)",
		DefaultSocket, DefaultAddress, AddressVariable))
	return f
}

// Resolve returns where the client connects: the option, else
// ZESDR_ADDRESS, else its own machine, the Unix socket where a socket is
// at its path and localhost:443 otherwise (ARCH-101). A value that does
// not parse is refused, naming its option or variable.
func (f *ClientFlags) Resolve(env Environment) (Address, error) {
	// The option, then the variable.
	if f.device != "" {
		return parse(f.device, FromOption, "--"+OptionDevice)
	}
	if value, ok := lookup(env, AddressVariable); ok {
		return parse(value, FromEnvironment, AddressVariable)
	}

	// Else the default: the Unix socket where one exists, else localhost.
	if info, err := os.Stat(DefaultSocket); err == nil && info.Mode().Type() == os.ModeSocket {
		return Address{Value: DefaultSocket, Source: FromDefault}, nil
	}
	return Address{Value: DefaultAddress, Source: FromDefault}, nil
}
