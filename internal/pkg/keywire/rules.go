package keywire

import (
	"net/url"
	"strconv"
	"strings"
)

// CanonicalHTTPS reports whether s is an https origin in its one spelling:
// scheme and host in lower case, a port only if it isn't 443, and no user,
// path, query or fragment. An IPv6 address holds no IPv4 one, for the apps and
// Go would write that differently.
func CanonicalHTTPS(s string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || s != "https://"+u.Host || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if strings.HasPrefix(u.Host, "[") {
		if !canonicalHost("[" + u.Hostname() + "]") {
			return false
		}
	} else if strings.ContainsFunc(u.Hostname(), notInHost) {
		return false
	}
	if u.Port() == "" {
		return true
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	return err == nil && port != 0 && port != 443 && strconv.FormatUint(port, 10) == u.Port()
}

func notInHost(r rune) bool {
	return (r < 'a' || r > 'z') && (r < '0' || r > '9') && !strings.ContainsRune(".-_", r)
}
