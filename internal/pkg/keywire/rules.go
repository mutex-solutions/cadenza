package keywire

import (
	"net/url"
	"strconv"
	"strings"
)

// Strongest is the strongest of the warnings: yes over unknown over no. A
// value that is none of the three counts as unknown.
func Strongest(warnings ...Admin) Admin {
	out := AdminNo
	for _, w := range warnings {
		switch w {
		case AdminYes:
			return AdminYes
		case AdminNo:
		default:
			out = AdminUnknown
		}
	}
	return out
}

// CanonicalHTTPS reports whether s is an https origin in its one spelling:
// scheme and host in lower case, a port only if it isn't 443, and no user,
// path, query or fragment.
func CanonicalHTTPS(s string) bool {
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || s != "https://"+u.Host || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if strings.ContainsFunc(u.Hostname(), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9') && !strings.ContainsRune(".-_:", r)
	}) {
		return false
	}
	if u.Port() == "" {
		return true
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	return err == nil && port != 0 && port != 443 && strconv.FormatUint(port, 10) == u.Port()
}

// CheckPath is where a helper asks whether request id may still use its key.
func CheckPath(id string) string { return requestPath(id, "check") }

// EndPath is where a helper reports that request id is over.
func EndPath(id string) string { return requestPath(id, "end") }

func requestPath(id, call string) string {
	return "/api/v1/key-requests/" + url.PathEscape(id) + "/" + call
}

// SocketPath is the helper's control socket on a system, by its runtime.GOOS
// name; empty for a system the helper doesn't run on.
func SocketPath(system string) string {
	switch system {
	case "linux":
		return "/run/cadenza-keyhelper/control.sock"
	case "darwin":
		// Not below /var/run: a Mac empties that when it starts, and launchd
		// makes no folder for a socket.
		return "/var/db/cadenza-keyhelper-run/control.sock"
	}
	return ""
}
