package httpapi

import (
	"net/http"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// codesPerMinute is how many pairing or device codes one address may try a
// minute, whichever accounts it signs in as (M1). The use case limits each
// account's wrong codes too.
const codesPerMinute = 20

// limitCodes refuses an address that typed too many codes this minute.
func (a *API) limitCodes(r *http.Request) error {
	if a.limiter.allow(clientIP(r, a.d.TrustedProxies)+"#codes", codesPerMinute, time.Minute) {
		return nil
	}
	return &kernel.Error{Kind: kernel.KindForbidden, Msg: "too many codes tried", Fix: "wait a minute and try again"}
}
