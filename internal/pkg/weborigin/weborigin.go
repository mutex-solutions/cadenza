package weborigin

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

// Same reports whether origin is the request's own origin. The scheme is the
// connection's TLS, else a proxy's X-Forwarded-Proto, else the URL's, else
// secureFallback. Host names compare without case, and an omitted port means
// the scheme's default port.
func Same(r *http.Request, origin string, secureFallback bool) bool {
	u, err := url.Parse(origin)
	if err != nil || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Host == "" {
		return false
	}
	scheme := requestScheme(r, secureFallback)
	if scheme == "" || !strings.EqualFold(u.Scheme, scheme) {
		return false
	}
	host, port := splitHostPort(r.Host)
	return strings.EqualFold(u.Hostname(), host) && effectivePort(scheme, u.Port()) == effectivePort(scheme, port)
}

// requestScheme is the scheme the browser used to reach the server.
func requestScheme(r *http.Request, secureFallback bool) string {
	if r.TLS != nil {
		return "https"
	}
	if s := firstProto(r.Header.Get("X-Forwarded-Proto")); s != "" {
		return s
	}
	if r.URL != nil && (r.URL.Scheme == "http" || r.URL.Scheme == "https") {
		return r.URL.Scheme
	}
	if secureFallback {
		return "https"
	}
	return "http"
}

func firstProto(v string) string {
	v = strings.ToLower(strings.TrimSpace(strings.SplitN(v, ",", 2)[0]))
	if v == "http" || v == "https" {
		return v
	}
	return ""
}

func splitHostPort(hostport string) (host, port string) {
	if h, p, err := net.SplitHostPort(hostport); err == nil {
		return h, p
	}
	return strings.Trim(hostport, "[]"), ""
}

func effectivePort(scheme, port string) string {
	if port != "" {
		return port
	}
	if scheme == "https" {
		return "443"
	}
	return "80"
}
