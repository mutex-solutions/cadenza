package httpapi

import (
	"net"
	"net/http"
	"net/netip"
)

// proxyHeaders are set by a proxy in front of the server; a request that
// carries any of them came from somewhere else, whatever its address.
var proxyHeaders = []string{"X-Forwarded-For", "X-Real-Ip", "Forwarded", "Cf-Connecting-Ip", "True-Client-Ip", "X-Client-Ip", "Fly-Client-Ip"}

// loopback reports whether a request came from the server's own computer:
// a loopback address, not forwarded by a proxy.
func loopback(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !ip.Unmap().IsLoopback() {
		return false
	}
	for _, h := range proxyHeaders {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	return true
}

// setsUpWithoutToken reports whether first-run setup from this client needs
// no setup token: only on a Local server's own computer. A Public server
// always asks for it.
func (a *API) setsUpWithoutToken(r *http.Request) bool {
	public := a.d.Accounts != nil && a.d.Accounts.Public()
	return !public && loopback(r) && !a.crossSite(r)
}
