package httpapi

import (
	"net/http"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/ipkey"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// resolvesPerMinute is how many links one address may look up a minute:
// plenty for pasting, little for probing which ids exist.
const resolvesPerMinute = 120

// linkHandlers serve links/resolve, which works signed in or not: the
// owner's cookie or token, when there is a valid one, opens private links.
func (a *API) linkHandlers() map[string]handler {
	return map[string]handler{
		"link-resolve": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			if !a.limiter.allow(ipkey.Key(clientIP(r, a.d.TrustedProxies))+"#links", resolvesPerMinute, time.Minute) {
				return &kernel.Error{Kind: kernel.KindForbidden, Msg: "too many links looked up", Fix: "wait a minute and try again"}
			}
			out, err := a.d.Links.Resolve(r.Context(), a.optionalOwner(r), r.URL.Query().Get("url"))
			if err != nil {
				return err
			}
			return ok(w, specmap.LinkResolutionToSpec(out))
		},
	}
}

// optionalOwner is the signed-in owner, or empty for anyone else: no
// credentials, expired ones, or an agent's key.
func (a *API) optionalOwner(r *http.Request) kernel.OwnerID {
	p, err := a.authenticate(r, spec.AuthOwner)
	if err != nil {
		return ""
	}
	return p.Owner
}
