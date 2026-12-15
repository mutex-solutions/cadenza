package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// machineRoutes list, rename and remove machines and their sessions.
func (a *API) machineRoutes() map[string]handler {
	return map[string]handler{
		"machines": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Access.Machines(r.Context(), p.Owner)
			if err != nil {
				return err
			}
			return ok(w, specmap.MachineListToSpec(out))
		},
		"machine-rename": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.RenameMachineInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Access.RenameMachine(r.Context(), p.Owner, r.PathValue("id"), in.Name))
		},
		"machine-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Access.RemoveMachine(r.Context(), p.Owner, r.PathValue("id")))
		},
		"session-revoke": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Access.RevokeSession(r.Context(), p.Owner, r.PathValue("id")))
		},
	}
}
