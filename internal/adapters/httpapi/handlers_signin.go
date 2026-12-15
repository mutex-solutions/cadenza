package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// signinHandlers serve the public calls that sign a browser or app in (ADR-0015).
func (a *API) signinHandlers() map[string]handler {
	sg := func() *access.Signin { return a.d.Signin }
	return map[string]handler{
		"signin-methods": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			return respond(w)(sg().Methods(r.Context()))
		},
		"passkey-login-start": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			return respond(w)(sg().PasskeyLoginStart(r.Context()))
		},
		"passkey-login-finish": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.CeremonyInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return a.signedIn(w)(sg().PasskeyLoginFinish(r.Context(), a.client(w, r, false), in))
		},
		"email-link": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.EmailLinkInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, sg().EmailLink(r.Context(), a.client(w, r, true), in.Email))
		},
		"email-link-finish": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.EmailLinkFinishInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return a.signedIn(w)(sg().EmailLinkFinish(r.Context(), a.client(w, r, false), in.Token))
		},
		"recovery-signin": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.RecoveryInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return a.signedIn(w)(sg().RecoverySignin(r.Context(), a.client(w, r, false), in.Code))
		},
		"sso-start": a.ssoStart,
		"app-token": a.appToken,
	}
}

// signinAccountHandlers serve the signed-in person's passkeys, devices and log,
// and the server's sign-in settings.
func (a *API) signinAccountHandlers() map[string]handler {
	sg := func() *access.Signin { return a.d.Signin }
	return map[string]handler{
		"app-code": a.appCode,
		"passkeys": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(sg().Passkeys(r.Context(), p.Owner))
		},
		"passkey-add-start": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.PasskeyStartInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(sg().AddPasskeyStart(r.Context(), p, in.Name))
		},
		"passkey-add-finish": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.CeremonyInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(sg().AddPasskeyFinish(r.Context(), p, in))
		},
		"passkey-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sg().RemovePasskey(r.Context(), p.Owner, r.PathValue("id")))
		},
		"recovery-codes-new": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(sg().NewRecoveryCodes(r.Context(), p.Owner))
		},
		"email-address": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.EmailAddressInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, sg().SetEmail(r.Context(), p.Owner, in.Email))
		},
		"signin-devices": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(sg().Devices(r.Context(), p))
		},
		"signin-device-end": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sg().EndDevice(r.Context(), p, r.PathValue("id")))
		},
		"signin-devices-end-others": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sg().EndOtherDevices(r.Context(), p))
		},
		"security-log": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(sg().SecurityLog(r.Context(), p.Owner))
		},
		"signin-settings": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			return respond(w)(sg().Settings(r.Context()))
		},
		"signin-settings-set": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.SigninSettings
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(sg().SetSettings(r.Context(), p, in))
		},
	}
}

// signedIn finishes a sign-in: the browser gets its session cookie, and
// the token is returned too for apps that can't use cookies.
func (a *API) signedIn(w http.ResponseWriter) func(g access.Grant, err error) error {
	return func(g access.Grant, err error) error {
		if err != nil {
			return err
		}
		a.setSession(w, g.Token, g.Device.ExpiresAt)
		return ok(w, g.Output())
	}
}

// login signs in with the password kept from v0.1.
func (a *API) login(w http.ResponseWriter, r *http.Request, password string) error {
	g, out, err := a.d.Signin.PasswordLogin(r.Context(), a.client(w, r, false), password)
	if err != nil || g.Token == "" {
		return respond(w)(out, err)
	}
	a.setSession(w, g.Token, g.Device.ExpiresAt)
	return ok(w, out)
}

func (a *API) ssoStart(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
	var in spec.SSOStartInput
	if err := decode(r, &in); err != nil {
		return err
	}
	return respond(w)(a.d.Signin.SSOStart(r.Context(), a.client(w, r, true), a.signedInAs(r), in))
}

func (a *API) appCode(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.AppCodeInput
	if err := decode(r, &in); err != nil {
		return err
	}
	return respond(w)(a.d.Signin.AppCode(r.Context(), p, in))
}

func (a *API) appToken(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
	var in spec.AppTokenInput
	if err := decode(r, &in); err != nil {
		return err
	}
	return respond(w)(a.d.Signin.AppToken(r.Context(), access.Client{IP: clientIP(r), UserAgent: r.UserAgent()}, in))
}
