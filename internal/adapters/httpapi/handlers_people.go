package httpapi

import (
	"context"
	"maps"
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// peopleHandlers serve sending to people with their consent: Shared with
// you and share requests, Settings → People, invites, and agents' publish
// and send requests.
func (a *API) peopleHandlers() map[string]handler {
	sh := a.d.Sharing
	hs := map[string]handler{
		"shared": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			q := r.URL.Query()
			list := sh.Shared
			if what := q.Get("what"); what != "" {
				list = func(ctx context.Context, owner kernel.OwnerID, from string) (sharing.SharedList, error) {
					return sh.SharedWhat(ctx, owner, from, what)
				}
			} else if q.Get("pages") == "true" {
				list = sh.SharedWithPages
			}
			out, err := list(r.Context(), p.Owner, q.Get("from"))
			if err != nil {
				return err
			}
			return readingJSON(w, r, specmap.SharedListToSpec(out))
		},
		"shared-copy": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.SharedCopyToSpec)(sh.SharedCopy(r.Context(), p.Owner, r.PathValue("id"))))
		},
		"shared-file": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := sh.SharedFile(r.Context(), p.Owner, r.PathValue("id"), r.PathValue("sha256"))
			return respond(w)(specmap.FileURLToSpec(out), err)
		},
		"shared-title": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.ShareTitleToSpec)(sh.SharedTitle(r.Context(), p.Owner, r.PathValue("id"))))
		},
		"shared-decide": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ShareDecisionInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.SharedItemToSpec)(sh.Answer(r.Context(), p.Owner, r.PathValue("id"), sharing.Answer(in))))
		},
		"shared-undo": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.SharedItemToSpec)(sh.Undo(r.Context(), p.Owner, r.PathValue("id"))))
		},
		"shared-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sh.RemoveShared(r.Context(), p.Owner, r.PathValue("id")))
		},
		"shared-report": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ShareReportInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, sh.ReportShared(r.Context(), p.Owner, r.PathValue("id"), in.Reason, in.Version))
		},
		"invite-claim": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.InviteTokenInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.SharedListToSpec)(sh.ClaimInvite(r.Context(), p.Owner, in.Token)))
		},
		"publish-requests": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.PublishRequestListToSpec)(sh.PublishRequests(r.Context(), p.Owner)))
		},
		"publish-request-decide": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.PublishDecisionInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := sh.DecidePublish(r.Context(), p.Owner, r.PathValue("id"), sharing.PublishAnswer(in))
			return respond(w)(specmap.AgentShareOutputToSpec(out), err)
		},
		"publish-request-undo": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sh.UndoPublishDecision(r.Context(), p.Owner, r.PathValue("id")))
		},
	}
	maps.Copy(hs, a.personHandlers())
	return hs
}

// personHandlers serve Settings → People and one person's page.
func (a *API) personHandlers() map[string]handler {
	sh := a.d.Sharing
	always := func(on bool) handler {
		return func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sh.Always(r.Context(), p.Owner, r.PathValue("id"), on))
		}
	}
	block := func(on bool) handler {
		return func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sh.Block(r.Context(), p.Owner, r.PathValue("id"), on))
		}
	}
	return map[string]handler{
		"people": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.PeopleSettingsToSpec)(sh.People(r.Context(), p.Owner)))
		},
		"people-set": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.PeopleInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := sh.SetPeople(r.Context(), p.Owner, specmap.PeopleInputFromSpec(in))
			return respond(w)(specmap.PeopleSettingsToSpec(out), err)
		},
		"people-find": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.PeopleFoundToSpec)(sh.FindPeople(r.Context(), p.Owner, r.URL.Query().Get("q"))))
		},
		"person": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.PersonPageToSpec)(sh.Person(r.Context(), p.Owner, r.PathValue("id"))))
		},
		"person-always":        always(true),
		"person-always-remove": always(false),
		"person-block":         block(true),
		"person-unblock":       block(false),
		"person-take-back": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sh.TakeBackFrom(r.Context(), p.Owner, r.PathValue("id")))
		},
	}
}
