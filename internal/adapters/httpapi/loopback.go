package httpapi

import (
	"net"
	"net/http"
	"net/netip"
)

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
	return homeHeaders(r.Header, false)
}

// setsUpWithoutToken reports whether first-run setup from this client needs
// no setup token: only on a Local server's own computer. A Public server
// always asks for it.
func (a *API) setsUpWithoutToken(r *http.Request) bool {
	public := a.d.Accounts != nil && a.d.Accounts.Public()
	return !public && loopback(r) && !a.crossSite(r)
}
