package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// version reports the server, API and effective server mode.
func (a *API) version(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
	has, err := a.d.Access.HasOwner(r.Context())
	if err != nil {
		return err
	}
	mode := a.d.Mode
	if a.d.Accounts != nil {
		mode = a.d.Accounts.Mode()
	}
	return ok(w, spec.Version{Server: a.d.Version, API: spec.APIVersion, MinCLIVersion: a.d.MinCLIVersion, MinAppVersion: a.d.MinAppVersion,
		SetupNeeded: !has && !a.d.Signin.ClaimByEmail(), SetupByEmail: !has && a.d.Signin.SetupByEmail(),
		OwnerUnclaimed: !has && a.d.Signin.ClaimByEmail(), Mode: mode, Legal: a.d.LegalLinks, WebSources: a.d.WebSources,
		TurnstileSiteKey: a.humanSiteKey()})
}

// ownerRoutes are the owner's version, sign-in, threads, answers and events.
func (a *API) ownerRoutes() map[string]handler {
	return map[string]handler{
		"version": a.version,
		"login": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.LoginInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return a.login(w, r, in.Password)
		},
		"logout": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			token := bearer(r)
			if token == "" {
				token = a.cookieValue(r, CookieName)
			}
			a.clearSession(w)
			return done(w, a.d.Signin.Signout(r.Context(), token))
		},
		"thread-view": a.threadView,
		"thread-read": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Library.MarkRead(r.Context(), p.Owner, r.PathValue("id")))
		},
		"sessions": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Access.Sessions(r.Context(), p.Owner)
			if err != nil {
				return err
			}
			return ok(w, specmap.SessionListToSpec(out))
		},
		"devices": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Notify.Devices(r.Context(), p.Owner)
			if err != nil {
				return err
			}
			return ok(w, specmap.DeviceListToSpec(out))
		},
		"thread-status": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ThreadStatusInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, a.d.Library.SetThreadStatus(r.Context(), p.Owner, r.PathValue("id"), specmap.ThreadStatusInputFromSpec(in)))
		},
		"answer": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.AnswerInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Library.Answer(r.Context(), p.Owner, r.PathValue("id"), specmap.AnswerInputFromSpec(in))
			if err != nil {
				return err
			}
			return ok(w, specmap.ReplyOutputToSpec(out))
		},
		"dismiss": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Library.Dismiss(r.Context(), p.Owner, r.PathValue("id")))
		},
		"add-reply": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ReplyInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Library.AddReply(r.Context(), p.Owner, specmap.ReplyInputFromSpec(in))
			if err != nil {
				return err
			}
			return writeJSON(w, http.StatusCreated, specmap.ReplyOutputToSpec(out))
		},
		"events":        a.events,
		"events-stream": a.stream,
	}
}
