package httpapi

import (
	"context"
	"net/http"
	"net/netip"

	"github.com/mutex-solutions/cadenza/internal/pkg/ipkey"
)

// codesPerMinute is how many pairing or device codes one address may try a
// minute, whichever accounts it signs in as (M1). The use case limits each
// account's wrong codes too.
const codesPerMinute = 20

// limitCodes refuses an address that typed too many wrong codes this minute.
// Only failed tries are counted (codeFailed): a busy owner or a benchmark
// approving real codes never uses up the allowance.
func (a *API) limitCodes(r *http.Request) error {
	key := codeLimitKey(r, a.d.TrustedProxies)
	if a.limiter.under(key, codesPerMinute) {
		return nil
	}
	return a.limiter.refuse(key)
}

// codeFailed counts a code that did not work against the address's minute.
func (a *API) codeFailed(r *http.Request) {
	a.limiter.allow(codeLimitKey(r, a.d.TrustedProxies), codesPerMinute)
}

// Emailed codes per client address and minute: every code typed counts,
// before it is checked, so requests at once can't get past the limit. The
// phone app has no human check, so its requests get less.
const (
	appCodesPerMinute  = codesPerMinute / 2
	appEmailsPerMinute = 5
)

// withCodeLimit runs try, an attempt with an emailed code, if the client's
// address has room for one more code this minute (perMinute).
func (a *API) withCodeLimit(r *http.Request, perMinute int, try func(ctx context.Context) error) error {
	key := ipkey.Key(clientIP(r, a.d.TrustedProxies)) + "#email-codes"
	if perMinute < codesPerMinute {
		key += "#app"
	}
	if err := a.limiter.check(key, perMinute); err != nil {
		return err
	}
	return try(r.Context())
}

// limitAppEmails refuses an address that asked for too many codes for the
// phone app this minute, on top of the limit every caller of email-link has.
func (a *API) limitAppEmails(r *http.Request) error {
	return a.limiter.check(ipkey.Key(clientIP(r, a.d.TrustedProxies))+"#email-app", appEmailsPerMinute)
}

func codeLimitKey(r *http.Request, trusted []netip.Prefix) string {
	return ipkey.Key(clientIP(r, trusted)) + "#codes"
}
