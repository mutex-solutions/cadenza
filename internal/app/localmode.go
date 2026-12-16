package app

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Local mode (ADR-0011, readiness question 3) is one person's space on a
// private network: it listens only on loopback, private networks (RFC 1918,
// IPv6 ULA) and Tailscale (100.64.0.0/10), refuses to start with a public
// address or URL, and refuses requests from, or forwarded from, a public
// address.

// ConsoleKeyFile is the server console's key in the data folder. The
// `cadenza-server device` commands read it to approve devices.
const ConsoleKeyFile = "console.key"

// privateSuffixes are host names that never resolve on the internet.
var privateSuffixes = []string{".local", ".lan", ".home", ".internal", ".home.arpa", ".localhost", ".test", ".ts.net"}

// tailscale is Tailscale's address range (carrier-grade NAT space).
var tailscale = netip.MustParsePrefix("100.64.0.0/10")

// privateAddr reports whether ip is reachable only from this computer or a
// private network.
func privateAddr(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || tailscale.Contains(ip)
}

// privateHost reports whether a host name or address in a URL or listen
// address is private. An empty host (all interfaces) is judged by the
// requests it gets, not here.
func privateHost(host string) bool {
	host = strings.Trim(strings.ToLower(host), "[]")
	if host == "" {
		return true
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.IsUnspecified() || privateAddr(ip)
	}
	if host == "localhost" || !strings.Contains(host, ".") {
		return true
	}
	for _, s := range privateSuffixes {
		if strings.HasSuffix(host, s) {
			return true
		}
	}
	return false
}

// resolveMode settles the startup mode. Precedence for the effective mode:
// CADENZA_MODE (which locks it), then the stored server_mode setting, then
// this startup default. Unset, a server whose URL and listen address are
// private runs in Local mode and any other in Public mode, so a server
// already on the internet keeps working after an upgrade.
func (c *Config) resolveMode() error {
	public := c.publicAddress()
	switch c.Mode {
	case "":
		c.Mode = spec.ModeLocal
		if public != "" {
			c.Mode = spec.ModePublic
		}
	case spec.ModeLocal:
		if public != "" {
			return fmt.Errorf("CADENZA_MODE is local, which refuses public addresses, but %s is public; "+
				"use a private address (home network or Tailscale) or set CADENZA_MODE=public", public)
		}
	case spec.ModePublic:
	default:
		return fmt.Errorf("CADENZA_MODE must be local or public")
	}
	return nil
}

// publicAddress names the first public setting, or "".
func (c *Config) publicAddress() string {
	if u, err := url.Parse(c.PublicURL); err == nil && !privateHost(u.Hostname()) {
		return "CADENZA_PUBLIC_URL " + c.PublicURL
	}
	if host, _, err := net.SplitHostPort(c.Addr); err == nil && !privateHost(host) {
		return "CADENZA_ADDR " + c.Addr
	}
	return ""
}

// Local reports whether the server runs in Local mode.
func (c Config) Local() bool { return c.Mode == spec.ModeLocal }

// mode is the mode told to the apps; a Config not read by LoadConfig (tests)
// runs as Public, with no device approval.
func (c Config) mode() string {
	if c.Local() {
		return spec.ModeLocal
	}
	return spec.ModePublic
}

// forwardHeaders name the client in front of a proxy.
var forwardHeaders = []string{"X-Forwarded-For", "X-Real-Ip", "Forwarded", "Cf-Connecting-Ip", "True-Client-Ip"}

// fromPrivate reports whether a request came from a private address and
// was not forwarded from a public one.
func fromPrivate(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !privateAddr(ip) {
		return false
	}
	for _, h := range forwardHeaders {
		for _, v := range r.Header.Values(h) {
			if !forwardedPrivate(v) {
				return false
			}
		}
	}
	return true
}

// forwardedPrivate checks every address in one forwarding header value,
// such as "203.0.113.7, 10.0.0.2" or `for="[2001:db8::1]:443";proto=https`.
func forwardedPrivate(v string) bool {
	for _, part := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ';' }) {
		part = strings.TrimSpace(part)
		if k, val, ok := strings.Cut(part, "="); ok {
			if !strings.EqualFold(strings.TrimSpace(k), "for") {
				continue
			}
			part = strings.Trim(strings.TrimSpace(val), `"`)
		}
		if host, _, err := net.SplitHostPort(part); err == nil {
			part = host
		}
		ip, err := netip.ParseAddr(strings.Trim(part, "[]"))
		if err != nil || !privateAddr(ip) {
			return false
		}
	}
	return true
}

// localOnly refuses requests from public addresses while local() says the
// server's effective mode is Local: CADENZA_MODE, the stored setting or the
// startup default (package account).
func localOnly(next http.Handler, local func() bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if local() && !fromPrivate(r) {
			http.Error(w, "This Cadenza server is in Local mode and answers only its own network.", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// writeConsoleKey stores a fresh console key in the data folder, readable
// only by the account running the server, and returns it.
func writeConsoleKey(dir, key string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create the data folder: %w", err)
	}
	path := filepath.Join(dir, ConsoleKeyFile)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(key+"\n"), 0o600); err != nil {
		return fmt.Errorf("write the console key: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("write the console key: %w", err)
	}
	return nil
}
