package httpapi

import (
	"context"
	"net/http"
	"net/netip"

	"github.com/mutex-solutions/cadenza/internal/kernel"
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
	if a.limiter.under(codeLimitKey(r, a.d.TrustedProxies), codesPerMinute) {
		return nil
	}
	return &kernel.Error{Kind: kernel.KindForbidden, Msg: "too many codes tried", Fix: "wait a minute and try again"}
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
	if !a.limiter.allow(key, perMinute) {
		return &kernel.Error{Kind: kernel.KindForbidden, Msg: "too many codes tried", Fix: "wait a minute and try again"}
	}
	return try(r.Context())
}

// limitAppEmails refuses an address that asked for too many codes for the
// phone app this minute, on top of the limit every caller of email-link has.
func (a *API) limitAppEmails(r *http.Request) error {
	if a.limiter.allow(ipkey.Key(clientIP(r, a.d.TrustedProxies))+"#email-app", appEmailsPerMinute) {
		return nil
	}
	return &kernel.Error{Kind: kernel.KindForbidden, Msg: "too many attempts", Fix: "wait a minute and try again"}
}

func codeLimitKey(r *http.Request, trusted []netip.Prefix) string {
	return ipkey.Key(clientIP(r, trusted)) + "#codes"
}
