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
	mode := a.d.Mode
	if a.d.Accounts != nil {
		mode = a.d.Accounts.Mode()
	}
	methods, has, err := a.d.Signin.SetupMethods(r.Context(), a.client(w, r, false))
	if err != nil {
		return err
	}
	addresses, discovery := a.addresses(mode, linkbase.From(r.Context()))
	return ok(w, spec.Version{Server: a.d.Version, API: spec.APIVersion, MinCLIVersion: a.d.MinCLIVersion, MinAppVersion: a.d.MinAppVersion,
		SetupNeeded: !has && !a.d.Signin.ClaimByEmail(), SetupByEmail: !has && a.d.Signin.SetupByEmail(),
		SetupTokenNeeded: !has && a.setupTokenNeeded(r), OwnerUnclaimed: !has && a.d.Signin.ClaimByEmail(), Mode: mode, Legal: a.d.LegalLinks, WebSources: a.webSources(mode), HostedOff: a.d.HostedOff,
		Signup: a.signupMode(has, methods), TurnstileSiteKey: a.humanSiteKey(),
		SigninMethods: specmap.SigninMethodNames(methods), ShareHosts: nonNil(a.d.ShareHosts), LinksAt: a.linksAt(r.Context()),
		Push: spec.PushCapability{Web: true, Apps: a.d.PushApps}, Addresses: addresses, Discovery: discovery,
		Features: a.features(), ServerID: a.serverIDFor(r)})
}

// serverIDFor is the server's id for somebody signed in. Nobody else hears it:
// it would tell that two addresses are the same server.
func (a *API) serverIDFor(r *http.Request) string {
	if a.optionalOwner(r) == "" {
		return ""
	}
	return a.d.ServerID
}

// setupTokenNeeded reports whether setup from this client needs the setup
// token, by the same test setup itself applies.
func (a *API) setupTokenNeeded(r *http.Request) bool {
	if a.d.Signin.ClaimByEmail() || a.d.Signin.SetupByEmail() {
		return false
	}
	return a.d.Access.CheckSetup("", a.setsUpWithoutToken(r)) != nil
}

// signupMode is open only when a new address can really sign up: open
// sign-up is on, the server has its owner, and email sign-in is offered.
func (a *API) signupMode(hasOwner bool, m access.SigninMethods) string {
	if !hasOwner || !m.EmailLink {
		return spec.SignupInvite
	}
	return specmap.Signup(a.d.Signin.Signup())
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
		"dismiss": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, a.d.Library.Dismiss(r.Context(), p.Owner, r.PathValue("id")))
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
