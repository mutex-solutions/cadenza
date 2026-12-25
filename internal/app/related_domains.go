package app

import (
	"net/netip"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// webAppUnrelated reports whether the web app's address shares no parent
// domain with the server's. Browsers then keep the session cookie from the
// web app's calls, so nobody can sign in there.
func (c Config) webAppUnrelated() bool {
	return !sameSite(hostOf(c.Hosted.WebURL), hostOf(c.PublicURL))
}

// sameSite reports whether browsers count two hosts as one site: the same
// host, or names under one domain somebody registered. A public suffix
// (co.uk, github.io) is not such a domain; an address literal matches only
// itself.
func sameSite(a, b string) bool {
	a, b = siteHost(a), siteHost(b)
	if a == b {
		return true
	}
	for _, h := range []string{a, b} {
		if _, err := netip.ParseAddr(h); err == nil {
			return false
		}
	}
	siteA, errA := publicsuffix.EffectiveTLDPlusOne(a)
	siteB, errB := publicsuffix.EffectiveTLDPlusOne(b)
	return errA == nil && errB == nil && siteA == siteB
}

func siteHost(h string) string { return strings.TrimSuffix(strings.ToLower(h), ".") }
