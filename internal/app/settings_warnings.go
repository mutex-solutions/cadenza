package app

import (
	"net"
	"net/netip"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/turnstile"
)

// onlyOne are settings that open something or act by themselves: 1 switches
// them on and nothing else, so that no other word does it by chance.
var onlyOne = []string{
	"CADENZA_AUTO_SECRET_KEY", "CADENZA_EXPO", "CADENZA_S3_CORS",
	"CADENZA_SHARE_HOSTS_LOOPBACK", "CADENZA_SSO_ALLOW_HTTP", "CADENZA_SSO_ALLOW_LOOPBACK",
}

// passedBy names those of onlyOne that hold a word which neither switches them
// on nor says off.
func passedBy(getenv func(string) string) (names []string) {
	for _, name := range onlyOne {
		set := getenv(name)
		switch strings.ToLower(strings.TrimSpace(set)) {
		case "", "0", "off", "false", "no":
			continue
		case "1":
			// The automatic key is read as it stands, so a space beside the 1 counts.
			if set == "1" || name != "CADENZA_AUTO_SECRET_KEY" {
				continue
			}
		}
		names = append(names, name)
	}
	return names
}

// warnAboutSettings logs settings that start but leave the server open or
// its web app unusable.
func (s *Server) warnAboutSettings() {
	if s.cfg.plainHTTP() {
		s.log.Warn("passwords and sign-ins reach this server unencrypted; put HTTPS in front and set CADENZA_PUBLIC_URL to the https address",
			"public_url", s.cfg.PublicURL)
	}
	if s.cfg.webPlainHTTP() {
		s.log.Warn("people sign in on a web app without HTTPS, so others can read their passwords and codes on the way; "+
			"put HTTPS in front of it and set CADENZA_WEB_URL to the https address", "web_url", s.cfg.Hosted.WebURL)
	}
	if s.cfg.publicWebURL() != "" && s.localNow() {
		s.log.Warn("the server is in Local mode and answers only its own network, but the web app's address is public; "+
			"use a private CADENZA_WEB_URL, or Public mode", "web_url", s.cfg.Hosted.WebURL)
	}
	if s.cfg.httpBesideProxy() {
		s.sayHTTPBesideProxy()
	}
	s.warnAboutTwoNames()
	for _, name := range s.cfg.passedBy {
		s.log.Warn("the value of " + name + " is ignored; write 1 to switch it on")
	}
	if turnstile.TestSecret(s.cfg.Accounts.TurnstileSecret) {
		s.log.Warn("Turnstile uses Cloudflare's test keys: the human check proves nothing; use real keys in production")
	}
}

// localNow reports whether the server is in Local mode, which a stored setting
// may have changed since the start.
func (s *Server) localNow() bool {
	if s.accounts == nil {
		return s.cfg.Local()
	}
	return !s.accounts.Public()
}

// httpBesideProxy reports whether people are meant to come over HTTPS, while
// the server's own port, which speaks plain HTTP, is open on every address of
// the computer, so it can be reached past the proxy.
func (c Config) httpBesideProxy() bool {
	host, _, err := net.SplitHostPort(c.Addr)
	if err != nil || !c.Secure() {
		return false
	}
	ip, err := netip.ParseAddr(host)
	return host == "" || (err == nil && ip.IsUnspecified())
}

// sayHTTPBesideProxy says who should reach the port. In a container the server
// always listens on every address and can't see where the port is published,
// so there it is a note and not a warning.
func (s *Server) sayHTTPBesideProxy() {
	if !s.cfg.ownInterfaces() {
		s.log.Info("the public address is https, but this port speaks plain http: publish it only where your HTTPS proxy reaches it, "+
			"such as 127.0.0.1 for a proxy on this computer", "addr", s.cfg.Addr)
		return
	}
	s.log.Warn("the public address is https, but this port also answers plain http on every network address of this computer; "+
		"if only your HTTPS proxy on this computer needs it, set CADENZA_ADDR to 127.0.0.1 and the port",
		"addr", s.cfg.Addr, "public_url", s.cfg.PublicURL)
}
