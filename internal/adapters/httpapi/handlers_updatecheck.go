package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// updateCheckHandlers serve the daily update check to the server's admins.
func (a *API) updateCheckHandlers() map[string]handler {
	return map[string]handler{
		"update-check": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			out, err := a.d.Accounts.UpdateCheck(r.Context())
			return reply(w, specmap.UpdateCheckToSpec(out, a.d.Version), err)
		},
		"update-check-set": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.UpdateCheckInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Accounts.SetUpdateCheck(r.Context(), p.Owner, in.On)
			return reply(w, specmap.UpdateCheckToSpec(out, a.d.Version), err)
		},
	}
}
