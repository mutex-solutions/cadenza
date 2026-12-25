package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// updateCheckHandlers serve the daily update check to the server's admins.
func (a *API) updateCheckHandlers() map[string]handler {
	return map[string]handler{
		"update-check": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			out, err := a.d.Accounts.UpdateCheck(r.Context())
			return reply(w, specmap.UpdateCheckToSpec(out, a.d.Version), err)
		},
		"update-check-set": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			// spec.UpdateCheckInput, told apart from a body that says neither.
			var in struct {
				On *bool `json:"on"`
			}
			if err := decode(r, &in); err != nil {
				return err
			}
			if in.On == nil {
				return kernel.Invalid("on is missing").WithFix(`send {"on": true} or {"on": false}`)
			}
			out, err := a.d.Accounts.SetUpdateCheck(r.Context(), p.Owner, *in.On)
			return reply(w, specmap.UpdateCheckToSpec(out, a.d.Version), err)
		},
	}
}
