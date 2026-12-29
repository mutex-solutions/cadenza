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

	"github.com/mutex-solutions/cadenza/internal/pkg/linkbase"
	"github.com/mutex-solutions/cadenza/internal/pkg/privatesource"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Local mode is one person's space on a
// private network: it listens only on loopback, private networks (RFC 1918,
// IPv6 ULA) and Tailscale (100.64.0.0/10), refuses to start with a public
// address or URL, and refuses requests from, or forwarded from, a public
// address.

// ConsoleKeyFile is the server console's key in the data folder. The
// `cadenza-server device` commands read it to approve devices.
const ConsoleKeyFile = "console.key"

// privateSuffixes are host names allowed in Local mode.
var privateSuffixes = []string{".local", ".lan", ".home", ".internal", ".home.arpa", ".localhost", ".test", ".ts.net"}

// privateHost reports whether a host name or address in a URL or listen
// address is private. An empty host (all interfaces) is judged by the
// requests it gets, not here.
func privateHost(host string) bool {
	host = strings.Trim(strings.ToLower(host), "[]")
	if host == "" {
		return true
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.IsUnspecified() || privatesource.Addr(ip)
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

func (c *Config) loadHomePassword(value string) error {
	set, on, err := parseOnOff("CADENZA_HOME_PASSWORD", value)
	if err != nil || !set {
		return err
	}
	if on && !c.homePasswordAllowed() {
		return fmt.Errorf("CADENZA_HOME_PASSWORD=on requires a private IP, localhost or a .local name for CADENZA_PUBLIC_URL and CADENZA_WEB_URL")
	}
	c.HomePassword = &on
	return nil
}

// Private DNS suffixes accepted for Local mode need not be private enough
// for password sign-in. Do not resolve arbitrary names to make this decision.
func (c Config) homePasswordAllowed() bool {
	for _, raw := range []string{c.PublicURL, c.Hosted.WebURL} {
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil {
			return false
		}
		host := strings.ToLower(u.Hostname())
		if host == "localhost" || strings.HasSuffix(host, ".local") {
			continue
		}
		ip, err := netip.ParseAddr(host)
		if err != nil || !privatesource.Addr(ip) {
			return false
		}
	}
	return c.PublicURL != ""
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

// plainHTTP reports a public address without HTTPS.
func (c *Config) plainHTTP() bool {
	return plainPublic(c.PublicURL)
}

// webPlainHTTP reports the same of a web app at another address.
func (c *Config) webPlainHTTP() bool { return c.Split() && plainPublic(c.Hosted.WebURL) }

func plainPublic(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "http" && !privateHost(u.Hostname())
}

// publicWebURL names the web app's address when it is public, or "". It does
// not settle the startup mode: a server that runs with such an address keeps
// its mode and starts, with a warning in Local mode.
func (c *Config) publicWebURL() string {
	if u, err := url.Parse(c.Hosted.WebURL); err == nil && !privateHost(u.Hostname()) {
		return "CADENZA_WEB_URL " + c.Hosted.WebURL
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

// localOnly refuses requests from public addresses while local() says the
// server's effective mode is Local: CADENZA_MODE, the stored setting or the
// startup default (package account).
func localOnly(next http.Handler, local func() bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if local() && !privatesource.Request(r) {
			http.Error(w, "This Cadenza server is in Local mode and answers only its own network.", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (c *Config) tailscaleServe() bool {
	u, err := url.Parse(c.PublicURL)
	return err == nil && u.Scheme == "https" && strings.HasSuffix(strings.ToLower(u.Hostname()), ".ts.net")
}

// Serve terminates TLS but preserves Host. Match the configured authority
// including its port, not an untrusted forwarding header or a direct port.
func (c *Config) requestOrigin(r *http.Request) string {
	base := linkbase.FromRequest(r, c.TrustedProxies)
	if host, ok := strings.CutPrefix(base, "http://"); ok && strings.EqualFold("https://"+host, c.PublicURL) && c.tailscaleServe() {
		return c.PublicURL
	}
	return base
}

// servesOthers reports whether CADENZA_PUBLIC_URL is this computer's own
// address, as when it is unset, but a request came in on another one: only a
// link to the address it used can work there. A name without a dot may be a
// proxy's own name for the server, which nobody else can open.
func (c *Config) servesOthers(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	return thisComputerHost(hostOf(c.PublicURL)) && !thisComputerHost(host) && strings.ContainsAny(host, ".:")
}

// thisComputerHost reports whether a host only reaches the computer it is
// opened on.
func thisComputerHost(host string) bool {
	host = strings.ToLower(host)
	ip, err := netip.ParseAddr(host)
	return host == "localhost" || strings.HasSuffix(host, ".localhost") || (err == nil && ip.Unmap().IsLoopback())
}

// requestBase points the file links a request gets at the address its
// client used, while local() says the server is in Local mode: a phone or
// browser that reached it by a LAN or Tailscale address can follow them,
// and the web app loads them as 'self'. In Public mode links keep
// CADENZA_PUBLIC_URL (and object storage signs its own), but file links
// follow the request too when that is only this computer's own address
// (servesOthers). The address is the Host header, already limited by
// checkHost, or a trusted proxy's X-Forwarded-Host; file links go back only
// to the client that sent it.
func (c *Config) requestBase(next http.Handler, local func() bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		with := linkbase.With
		if !local() {
			if with = linkbase.WithFiles; !c.servesOthers(r.Host) {
				next.ServeHTTP(w, r)
				return
			}
		}
		base := c.requestOrigin(r)
		if base == "" {
			next.ServeHTTP(w, r)
			return
		}
		inner := r.WithContext(with(r.Context(), base))
		next.ServeHTTP(w, inner)
		r.Pattern = inner.Pattern // the route the API matched, for the request log and metrics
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
