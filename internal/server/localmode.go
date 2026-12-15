package server

import (
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/account"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/server/httpapi"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// localOnly refuses, in Local mode, every request from an address on the
// internet (R34). A proxy in front names the client in X-Forwarded-For,
// X-Real-IP or Forwarded; any internet address there refuses the request too,
// so a proxy on this computer can't open a Local server to the internet.
// Naming more addresses only makes a refusal likelier, never less.
func localOnly(next http.Handler, mode func() string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mode() == spec.ModeLocal && !fromLocal(r) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(httpapi.StatusOf(kernel.KindForbidden))
			w.Write([]byte(`{"error":{"kind":"forbidden","message":"this Cadenza server is in Local mode: only this computer and its network can reach it",` +
				`"fix":"switch it to Public in Settings → Server mode, or set CADENZA_MODE=public"}}` + "\n"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// fromLocal reports whether every address the request names is local.
func fromLocal(r *http.Request) bool {
	for _, a := range clientAddrs(r) {
		ip, err := netip.ParseAddr(a)
		if err != nil || !account.LocalAllows(ip) {
			return false
		}
	}
	return true
}

// clientAddrs are the connection's address and any a proxy added. A request
// with no connection address was made in this process (tests, benchmarks),
// never over the network.
func clientAddrs(r *http.Request) []string {
	var out []string
	if r.RemoteAddr != "" {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		out = append(out, host)
	}
	for _, v := range r.Header.Values("X-Forwarded-For") {
		out = append(out, splitList(v)...)
	}
	for _, v := range r.Header.Values("X-Real-Ip") {
		out = append(out, strings.TrimSpace(v))
	}
	for _, v := range r.Header.Values("Forwarded") {
		for _, part := range splitList(strings.ReplaceAll(v, ";", ",")) {
			if k, val, ok := strings.Cut(part, "="); ok && strings.EqualFold(strings.TrimSpace(k), "for") {
				out = append(out, forwardedFor(val))
			}
		}
	}
	return out
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// forwardedFor is the address in a Forwarded for= value: "192.0.2.1",
// "\"[2001:db8::1]:4711\"" or an obfuscated name (which is not local).
func forwardedFor(v string) string {
	v = strings.Trim(strings.TrimSpace(v), `"`)
	if host, _, err := net.SplitHostPort(v); err == nil {
		v = host
	}
	return strings.Trim(v, "[]")
}
