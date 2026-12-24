package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/pkg/linkbase"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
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
	methods, err := a.d.Signin.Methods(r.Context(), a.client(w, r, false))
	if err != nil {
		return err
	}
	addresses, discovery := a.addresses(mode, linkbase.From(r.Context()))
	return ok(w, spec.Version{Server: a.d.Version, API: spec.APIVersion, MinCLIVersion: a.d.MinCLIVersion, MinAppVersion: a.d.MinAppVersion,
		SetupNeeded: !has && !a.d.Signin.ClaimByEmail(), SetupByEmail: !has && a.d.Signin.SetupByEmail(),
		SetupTokenNeeded: !has && a.setupTokenNeeded(r), OwnerUnclaimed: !has && a.d.Signin.ClaimByEmail(), Mode: mode, Legal: a.d.LegalLinks, WebSources: a.d.WebSources, HostedOff: a.d.HostedOff,
		Signup: a.signupMode(has, methods), TurnstileSiteKey: a.humanSiteKey(),
		SigninMethods: specmap.SigninMethodNames(methods), ShareHosts: nonNil(a.d.ShareHosts),
		Push: spec.PushCapability{Web: true, Apps: a.d.PushApps}, Addresses: addresses, Discovery: discovery,
		Features: spec.ServerFeatures()})
}

// setupTokenNeeded reports whether setup from this client needs the setup
// token, by the same test setup itself applies.
func (a *API) setupTokenNeeded(r *http.Request) bool {
	if a.d.Signin.ClaimByEmail() || a.d.Signin.SetupByEmail() {
		return false
	}
	return a.d.Access.CheckSetup("", loopback(r) && !a.crossSite(r)) != nil
}

// signupMode is open only when a new address can really sign up: open
// sign-up is on, the server has its owner, and email sign-in is offered.
func (a *API) signupMode(hasOwner bool, m access.SigninMethods) string {
	if !hasOwner || !m.EmailLink {
		return spec.SignupInvite
	}
	return specmap.Signup(a.d.Signin.Signup())
}

// adminStatus is the server's health and settings for its admins: whether
// email, file storage, push and Turnstile are set up and working, with the
// mode, sign-up and default quotas. It names no secret and no address.
func (a *API) adminStatus(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
	ctx := r.Context()
	out := spec.ServerStatus{Version: a.d.Version, Mode: a.d.Mode, Signup: specmap.Signup(a.d.Signin.Signup()),
		WebSources: a.d.WebSources, Push: spec.Check{Configured: true, OK: true, Detail: "browsers only"}}
	if a.d.Accounts != nil {
		out.Mode = a.d.Accounts.Mode()
		q := a.d.Accounts.DefaultQuota()
		out.Quotas = spec.AccountQuotaInput{MaxArtifacts: q.MaxArtifacts, MaxBytes: q.MaxBytes}
	}
	if a.d.PushApps {
		out.Push.Detail = "browsers and phone apps"
	}
	out.Email = spec.Check{Configured: a.d.Signin.MailReady(), Detail: "not set up: sign-in links, codes and invites can't be sent"}
	if out.Email.Configured {
		out.Email.OK, out.Email.Detail = true, ""
		if a.checks != nil {
			if err := a.checks.Mail(); err != nil {
				out.Email.OK, out.Email.Detail = false, "failing: the server log says why"
			}
		}
	}
	out.Storage = spec.Check{Configured: true, OK: true, Detail: a.d.StorageKind}
	if a.checks != nil {
		if err := a.checks.Storage(ctx); err != nil {
			out.Storage.OK, out.Storage.Detail = false, a.d.StorageKind+": failing, the server log says why"
			a.d.Log.Warn("admin status: storage check failed", "error", err)
		}
	}
	on := a.humanSiteKey() != ""
	out.Turnstile = spec.Check{Configured: on, OK: on}
	if !on {
		out.Turnstile.Detail = "off: public forms are not checked for bots"
	}
	return ok(w, out)
}

// nonNil makes JSON say [] not null.
func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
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
			return a.login(w, r, in)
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

// addresses are shown in Local mode only: a Public server doesn't tell the
// internet about its private networks.
func (a *API) addresses(mode, used string) ([]spec.ServerAddress, *spec.Discovery) {
	if mode != spec.ModeLocal || a.d.Addresses == nil {
		return nil, nil
	}
	return a.d.Addresses(used)
}
