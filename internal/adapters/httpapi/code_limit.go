package httpapi

import (
	"context"
	"net/http"
	"net/netip"
	"time"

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
	if a.limiter.under(codeLimitKey(r, a.d.TrustedProxies), codesPerMinute, time.Minute) {
		return nil
	}
	return &kernel.Error{Kind: kernel.KindForbidden, Msg: "too many codes tried", Fix: "wait a minute and try again"}
}

// codeFailed counts a code that did not work against the address's minute.
func (a *API) codeFailed(r *http.Request) {
	a.limiter.allow(codeLimitKey(r, a.d.TrustedProxies), codesPerMinute, time.Minute)
}

// withCodeLimit runs try, an attempt with a typed code, under the address's
// limit on wrong codes, and counts it against the limit when it fails.
func (a *API) withCodeLimit(r *http.Request, try func(ctx context.Context) error) error {
	if err := a.limitCodes(r); err != nil {
		return err
	}
	err := try(r.Context())
	if err != nil {
		a.codeFailed(r)
	}
	return err
}

func codeLimitKey(r *http.Request, trusted []netip.Prefix) string {
	return ipkey.Key(clientIP(r, trusted)) + "#codes"
}
