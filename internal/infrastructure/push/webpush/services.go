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

// chromiumStaging is the service of every Chromium build that is not stable
// Chrome: Chromium itself, Chrome Beta, Dev and Canary. It is
// kPushMessagingStagingGcmEndpoint in Chromium's
// components/push_messaging/push_messaging_constants.cc, which names this one
// host, so its subdomains are not allowed.
const chromiumStaging = "jmt17.google.com"

// knownService reports whether host is one of services or a subdomain of one;
// nil services are the browsers' own.
func knownService(host string, services []string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if services == nil {
		if host == chromiumStaging {
			return true
		}
		services = DefaultServices
	}
	for _, s := range services {
		s = strings.ToLower(strings.TrimSpace(s))
		if s != "" && (host == s || strings.HasSuffix(host, "."+s)) {
			return true
		}
	}
	return false
}
