package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/access"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// peopleHandlers serve sending to people with their consent: Shared with
// you and share requests, Settings → People, invites, and agents' publish
// and send requests.
func (a *API) peopleHandlers() map[string]handler {
	sh := a.d.Sharing
	always := func(on bool) handler {
		return func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return done(w, sh.Always(r.Context(), p.Owner, r.PathValue("id"), on))
		}
	}
	block := func(on bool) handler {
		return func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return done(w, sh.Block(r.Context(), p.Owner, r.PathValue("id"), on))
		}
	}
	return map[string]handler{
		"shared": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return respond(w)(sh.Shared(r.Context(), p.Owner, r.URL.Query().Get("from")))
		},
		"shared-copy": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return respond(w)(sh.SharedCopy(r.Context(), p.Owner, r.PathValue("id")))
		},
		"shared-file": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return respond(w)(sh.SharedFile(r.Context(), p.Owner, r.PathValue("id"), r.PathValue("sha256")))
		},
		"shared-title": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return respond(w)(sh.SharedTitle(r.Context(), p.Owner, r.PathValue("id")))
		},
		"shared-decide": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			var in spec.ShareDecisionInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(sh.Decide(r.Context(), p.Owner, r.PathValue("id"), in.Decision))
		},
		"shared-undo": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return respond(w)(sh.Undo(r.Context(), p.Owner, r.PathValue("id")))
		},
		"people": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return respond(w)(sh.People(r.Context(), p.Owner))
		},
		"people-set": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			var in spec.PeopleInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(sh.SetPeople(r.Context(), p.Owner, in))
		},
		"person": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return respond(w)(sh.Person(r.Context(), p.Owner, r.PathValue("id")))
		},
		"person-always":        always(true),
		"person-always-remove": always(false),
		"person-block":         block(true),
		"person-unblock":       block(false),
		"person-take-back": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return done(w, sh.TakeBackFrom(r.Context(), p.Owner, r.PathValue("id")))
		},
		"invite-claim": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			var in spec.InviteTokenInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(sh.ClaimInvite(r.Context(), p.Owner, in.Token))
		},
		"invite-stop": func(w http.ResponseWriter, r *http.Request, _ *access.Principal) error {
			var in spec.InviteTokenInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, sh.StopInvites(r.Context(), in.Token))
		},
		"publish-requests": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			return respond(w)(sh.PublishRequests(r.Context(), p.Owner))
		},
		"publish-request-decide": func(w http.ResponseWriter, r *http.Request, p *access.Principal) error {
			var in spec.PublishDecisionInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(sh.DecidePublish(r.Context(), p.Owner, r.PathValue("id"), in.Decision))
		},
	}
}
