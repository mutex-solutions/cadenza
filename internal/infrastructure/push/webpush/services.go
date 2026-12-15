package webpush

import "strings"

// DefaultServices are the browsers' push services a "webpush" subscription
// may point at: Chrome and other Chromium browsers (FCM), Firefox (Mozilla
// autopush), Safari (Apple) and Edge (Microsoft WNS). Each entry matches the
// host and its subdomains.
var DefaultServices = []string{
	"fcm.googleapis.com",
	"push.services.mozilla.com",
	"push.apple.com",
	"notify.windows.com",
}

// knownService reports whether host is one of services or a subdomain of one.
func knownService(host string, services []string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, s := range services {
		s = strings.ToLower(strings.TrimSpace(s))
		if s != "" && (host == s || strings.HasSuffix(host, "."+s)) {
			return true
		}
	}
	return false
}
