package httpapi

import (
	"context"
	"net/http"
	"net/netip"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/ipkey"
)

// codesPerMinute is how many pairing or device codes one address may try a
// minute, whichever accounts it signs in as. The use case limits each
// account's wrong codes too.
const codesPerMinute = 20

// takeCode counts a pairing, device or connection code typed from r's
// address before it is checked, refusing an address over codesPerMinute.
// Counting first means requests sent at once can't all pass the check;
// codeTried gives the count back for a code that matched, so a busy owner or
// a benchmark approving real codes never uses up the allowance.
func (a *API) takeCode(r *http.Request) error {
	return a.limiter.check(codeLimitKey(r, a.d.TrustedProxies), codesPerMinute)
}

// codeTried settles a code counted by takeCode: a wrong one stays counted.
func (a *API) codeTried(r *http.Request, wrong bool) {
	if !wrong {
		a.limiter.refund(codeLimitKey(r, a.d.TrustedProxies))
	}
}

// wrongCode reports whether err says a code matched no live request.
func wrongCode(err error) bool {
	return kernel.Is(err, kernel.KindNotFound) || kernel.Is(err, kernel.KindConflict)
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
