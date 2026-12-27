package linkbase

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
)

type (
	key      struct{}
	filesKey struct{}
)

// With returns ctx carrying base, a scheme://host[:port] origin.
func With(ctx context.Context, base string) context.Context {
	return context.WithValue(ctx, key{}, base)
}

// From is the base ctx carries, or "" when none was set.
func From(ctx context.Context) string {
	s, _ := ctx.Value(key{}).(string)
	return s
}

// WithFiles sets the address for file links alone: they go back only to the
// client that asked, while other links may be sent on to people by email. A
// link this server follows itself is made with "": no request may say where.
func WithFiles(ctx context.Context, base string) context.Context {
	return context.WithValue(ctx, filesKey{}, base)
}

// Files is the address for file links: the one set for them, else the one
// for every link.
func Files(ctx context.Context) string {
	if s, _ := ctx.Value(filesKey{}).(string); s != "" {
		return s
	}
	return From(ctx)
}

// FromRequest is the origin the client used to reach the server, such as
// "http://192.168.1.20:8080", or "" when the request names no plain
// host[:port]. The scheme is https over TLS and http otherwise. When the
// connection comes from one of trusted, the reverse proxies in front of the
// server (CADENZA_TRUSTED_PROXIES), their X-Forwarded-Proto and
// X-Forwarded-Host are used instead; from anyone else those headers are
// ignored.
func FromRequest(r *http.Request, trusted []netip.Prefix) string {
	scheme, host := "http", r.Host
	if r.TLS != nil {
		scheme = "https"
	}
	if fromProxy(r.RemoteAddr, trusted) {
		if p := firstValue(r.Header.Get("X-Forwarded-Proto")); p == "http" || p == "https" {
			scheme = p
		}
		if h := firstValue(r.Header.Get("X-Forwarded-Host")); h != "" {
			host = h
		}
	}
	host = strings.ToLower(host)
	u, err := url.Parse(scheme + "://" + host)
	if err != nil || u.Host != host || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" ||
		u.Hostname() == "" {
		return ""
	}
	return scheme + "://" + host
}

// fromProxy reports whether the connection's address is a trusted proxy.
func fromProxy(remote string, trusted []netip.Prefix) bool {
	if h, _, err := net.SplitHostPort(remote); err == nil {
		remote = h
	}
	addr, err := netip.ParseAddr(remote)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, p := range trusted {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// firstValue is the first of a header's comma-separated values: the one the
// proxy nearest the client wrote.
func firstValue(v string) string {
	return strings.ToLower(strings.TrimSpace(strings.SplitN(v, ",", 2)[0]))
}
