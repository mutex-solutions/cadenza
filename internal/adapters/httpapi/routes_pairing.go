package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/pkg/privatesource"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// pairingRoutes pair a CLI and mint session keys.
func (a *API) pairingRoutes() map[string]handler {
	return map[string]handler{
		"pair-start": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.PairStartInput
			if err := decode(r, &in); err != nil {
				return err
			}
			// The cap key is the peer, or the client a trusted proxy names; never
			// a forwarding header the client wrote itself.
			origin := access.PairOrigin{Private: privatesource.Request(r), Addr: clientIP(r, a.d.TrustedProxies)}
			out, err := a.d.Access.PairStart(r.Context(), in.Hostname, origin)
			if err != nil {
				return err
			}
			return writeJSON(w, http.StatusCreated, specmap.PairStartOutputToSpec(out))
		},
		"pair-poll": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.PairPollInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Access.PairPoll(r.Context(), r.PathValue("id"), in.Secret)
			if err != nil {
				return err
			}
			return ok(w, specmap.PairPollOutputToSpec(out))
		},
		"pair-approve": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.PairApproveInput
			if err := decode(r, &in); err != nil {
				return err
			}
			if err := a.takeCode(r); err != nil {
				return err
			}
			out, err := a.d.Access.PairApprove(r.Context(), p.Owner, in.Code, in.Name)
			a.codeTried(r, wrongCode(err))
			if err != nil {
				return err
			}
			return ok(w, specmap.PairApproveOutputToSpec(out))
		},
		"discover-pending": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.PendingPairingListToSpec)(a.d.Access.PendingPairings(r.Context())))
		},
		"session-key": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.SessionKeyInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Access.MintSessionKey(r.Context(), p, specmap.SessionKeyInputFromSpec(in))
			if err != nil {
				return err
			}
			return ok(w, specmap.SessionKeyOutputToSpec(out))
		},
		"session-end": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Access.RevokeSession(r.Context(), p.Owner, p.SessionID))
		},
	}
}
