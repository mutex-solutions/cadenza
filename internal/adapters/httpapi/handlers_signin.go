package httpapi

import (
	"context"
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// signinHandlers serve the public calls that sign a browser or app in.
func (a *API) signinHandlers() map[string]handler {
	sg := func() *access.Signin { return a.d.Signin }
	return map[string]handler{
		"signin-methods": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.SigninMethodsToSpec)(sg().Methods(r.Context(), a.client(w, r, false))))
		},
		"passkey-login-start": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.CeremonyOutputToSpec)(sg().PasskeyLoginStart(r.Context())))
		},
		"passkey-login-finish": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.CeremonyInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return a.signedIn(w)(sg().PasskeyLoginFinish(r.Context(), a.client(w, r, false), specmap.CeremonyInputFromSpec(in)))
		},
		"email-link": a.emailLink,
		"email-code": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.EmailCodeInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return a.withCodeLimit(r, codesPerMinute, func(ctx context.Context) error {
				return a.signedIn(w)(a.newOwnerTerms(ctx)(sg().EmailCodeSignin(ctx, a.client(w, r, false), in.Attempt, in.Code)))
			})
		},
		"invite-link-check": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.InviteTokenInput
			if err := decode(r, &in); err != nil {
				return err
			}
			// With the browser's cookie from here on, its tabs are known as one.
			joined, err := sg().CheckInviteLink(r.Context(), a.client(w, r, true), in.Token)
			if err != nil {
				return err
			}
			return ok(w, spec.InviteLinkCheckOutput{Joined: joined})
		},
		"invite-link-join": a.joinByLink,
		"email-link-finish": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.EmailLinkFinishInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return a.signedIn(w)(a.newOwnerTerms(r.Context())(sg().EmailLinkFinish(r.Context(), a.client(w, r, false), in.Token)))
		},
		"email-verify": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.EmailVerifyInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return done(w, sg().VerifyEmail(r.Context(), p.Owner, in.Token))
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

// emailLink emails a sign-in code and link to an address.
func (a *API) emailLink(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
	var in spec.EmailLinkInput
	if err := decode(r, &in); err != nil {
		return err
	}
	c := access.Client{IP: clientIP(r, a.d.TrustedProxies), UserAgent: r.UserAgent()}
	// The phone app has no human check: its requests get stricter limits.
	if in.AppKey != "" {
		if err := a.appOnly(r); err != nil {
			return err
		}
		if err := a.limitAppEmails(r); err != nil {
			return err
		}
	} else if err := a.checkHuman(r, "email-link", in.Turnstile); err != nil {
		return err
	} else {
		c = a.client(w, r, true)
	}
	if err := a.ownerTermsAccepted(r.Context(), in); err != nil {
		return err
	}
	return respond(w)(specmap.Result(specmap.EmailCodeSentToSpec)(a.d.Signin.EmailLink(r.Context(), c, in.Email, in.AppKey)))
}

// signinAccountHandlers serve the signed-in person's passkeys, devices and log,
// and the server's sign-in settings. Changing how the account signs in or is
// recovered needs a recent sign-in (Signin.SecurityChange).
func (a *API) signinAccountHandlers() map[string]handler {
	sg := func() *access.Signin { return a.d.Signin }
	return map[string]handler{
		"app-code": a.appCode,
		"passkeys": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.PasskeyListToSpec)(sg().Passkeys(r.Context(), p.Owner)))
		},
		"passkey-add-start": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.PasskeyStartInput
			if err := decode(r, &in); err != nil {
				return err
			}
			if err := sg().SecurityChange(r.Context(), p); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.CeremonyOutputToSpec)(sg().AddPasskeyStart(r.Context(), p, in.Name)))
		},
		"passkey-add-finish": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.CeremonyInput
			if err := decode(r, &in); err != nil {
				return err
			}
			if err := sg().SecurityChange(r.Context(), p); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.PasskeyAddedToSpec)(sg().AddPasskeyFinish(r.Context(), p, specmap.CeremonyInputFromSpec(in))))
		},
		"passkey-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			if err := sg().SecurityChange(r.Context(), p); err != nil {
				return err
			}
			return done(w, sg().RemovePasskey(r.Context(), p.Owner, r.PathValue("id")))
		},
		"recovery-codes-new": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			if err := sg().SecurityChange(r.Context(), p); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.RecoveryCodesToSpec)(sg().NewRecoveryCodes(r.Context(), p.Owner)))
		},
		"email-address": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.EmailAddressInput
			if err := decode(r, &in); err != nil {
				return err
			}
			if err := sg().SecurityChange(r.Context(), p); err != nil {
				return err
			}
			return done(w, sg().SetEmail(r.Context(), p.Owner, in.Email))
		},
		"email-verify-resend": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sg().ResendVerification(r.Context(), p.Owner))
		},
		"signin-devices": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.SigninDeviceListToSpec)(sg().Devices(r.Context(), p)))
		},
		"signin-device-end": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sg().EndDevice(r.Context(), p, r.PathValue("id")))
		},
		"signin-devices-end-others": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sg().EndOtherDevices(r.Context(), p))
		},
		"security-log": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.SecurityLogToSpec)(sg().SecurityLog(r.Context(), p.Owner)))
		},
		"signin-settings": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			return respond(w)(specmap.Result(specmap.SigninSettingsToSpec)(sg().Settings(r.Context())))
		},
		"signin-settings-set": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.SigninSettings
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.SigninSettingsToSpec)(sg().SetSettings(r.Context(), p, specmap.SigninSettingsFromSpec(in))))
		},
		"signin-settings-change": a.changeSigninSettings,
	}
}

// changeSigninSettings changes only the sign-in settings the admin named.
func (a *API) changeSigninSettings(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.SigninSettingsChange
	if err := decode(r, &in); err != nil {
		return err
	}
	if in.HomePassword != nil {
		if in.Passkey != nil || in.Password != nil || in.EmailLink != nil || in.SSO != nil || in.SSOChange != nil {
			return kernel.Invalid("change home network sign-in separately").WithFix("send only home_password and current_password")
		}
		return respond(w)(specmap.Result(specmap.SigninSettingsToSpec)(a.d.Signin.SetHomePassword(r.Context(), p, a.client(w, r, false), *in.HomePassword, in.CurrentPassword)))
	}
	return respond(w)(specmap.Result(specmap.SigninSettingsToSpec)(a.d.Signin.ChangeSettings(r.Context(), p, specmap.SigninSettingsChangeFromSpec(in))))
}

// signedIn finishes a sign-in: the browser gets its session cookie, and
// the token is returned too for apps that can't use cookies.
func (a *API) signedIn(w http.ResponseWriter) func(g access.Grant, err error) error {
	return func(g access.Grant, err error) error {
		if err != nil {
			return err
		}
		a.setSession(w, g.Token, g.Device.CookieUntil())
		return ok(w, specmap.SigninOutputToSpec(g.Output()))
	}
}

// ownerTermsAccepted refuses an emailed sign-in when the server has terms
// and the sign-in may make an account, unless the person accepted them:
// on a server open to sign-up any address's first sign-in makes its
// account, and while the owner is unclaimed the owner address's makes the
// owner. Every address gets the same answer, so it never says which ones
// have accounts or which is the owner's. While only the owner is
// unclaimed the phone app shows no terms, so that first sign-in happens in
// the browser; an open server's phone app shows them.
func (a *API) ownerTermsAccepted(ctx context.Context, in spec.EmailLinkInput) error {
	if a.d.Legal == nil || a.d.Legal.TermsVersion() == "" {
		return nil
	}
	if a.d.Signin.SignupOpen() {
		return a.d.Legal.CheckTerms(in.AcceptTerms)
	}
	unclaimed, err := a.d.Signin.OwnerUnclaimed(ctx)
	if err != nil || !unclaimed {
		return err
	}
	if in.AppKey != "" && in.AcceptTerms == "" {
		return kernel.Invalid("this server's terms are accepted at the first sign-in, in the browser").
			WithFix("choose Continue in the browser to sign in the first time")
	}
	return a.d.Legal.CheckTerms(in.AcceptTerms)
}

// newOwnerTerms records that the owner accepted the terms when the sign-in
// made the owner (ownerTermsAccepted checked them when the code was sent).
func (a *API) newOwnerTerms(ctx context.Context) func(g access.Grant, err error) (access.Grant, error) {
	return func(g access.Grant, err error) (access.Grant, error) {
		if err != nil || !g.NewOwner {
			return g, err
		}
		return g, a.d.Legal.RecordTerms(ctx, legal.OwnerSubject)
	}
}

// login signs in with the password kept from v0.1.
func (a *API) login(w http.ResponseWriter, r *http.Request, in spec.LoginInput) error {
	c := a.client(w, r, false)
	c.DeviceName, c.Press = in.DeviceName, in.RetryID
	g, out, err := a.d.Signin.PasswordLogin(r.Context(), c, in.Password)
	if err != nil || g.Token == "" {
		return respond(w)(specmap.SigninOutputToSpec(out), err)
	}
	a.setSession(w, g.Token, g.Device.CookieUntil())
	return ok(w, specmap.SigninOutputToSpec(out))
}

func (a *API) ssoStart(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
	var in spec.SSOStartInput
	if err := decode(r, &in); err != nil {
		return err
	}
	return respond(w)(specmap.Result(specmap.SSOStartOutputToSpec)(a.d.Signin.SSOStart(r.Context(), a.client(w, r, true), a.signedInAs(r), specmap.SSOStartInputFromSpec(in))))
}

func (a *API) appCode(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.AppCodeInput
	if err := decode(r, &in); err != nil {
		return err
	}
	return respond(w)(specmap.Result(specmap.AppCodeOutputToSpec)(a.d.Signin.AppCode(r.Context(), p, specmap.AppCodeInputFromSpec(in))))
}

func (a *API) appToken(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
	var in spec.AppTokenInput
	if err := decode(r, &in); err != nil {
		return err
	}
	exchange := func(ctx context.Context) error {
		return respond(w)(specmap.Result(specmap.AppTokenOutputToSpec)(a.d.Signin.AppToken(ctx,
			access.Client{IP: clientIP(r, a.d.TrustedProxies), UserAgent: r.UserAgent(), Origin: r.Header.Get("Origin")}, specmap.AppTokenInputFromSpec(in))))
	}
	if in.Grant == spec.GrantEmailCode {
		if err := a.appOnly(r); err != nil {
			return err
		}
		return a.withCodeLimit(r, appCodesPerMinute, exchange)
	}
	return exchange(r.Context())
}

func (a *API) joinByLink(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
	var in spec.InviteJoinInput
	if err := decode(r, &in); err != nil {
		return err
	}
	return a.withCodeLimit(r, codesPerMinute, func(ctx context.Context) error {
		if err := a.checkHuman(r, "invite-link-join", in.Turnstile); err != nil {
			return err
		}
		var terms string
		if a.d.Legal != nil {
			if err := a.d.Legal.CheckTerms(in.AcceptTerms); err != nil {
				return err
			}
			terms = a.d.Legal.TermsVersion()
		}
		g, codes, err := a.d.Signin.JoinByLink(ctx, a.client(w, r, false), access.LinkSignup{
			Token: in.Token, Name: in.Name, Terms: terms, NoPasskey: in.NoPasskey,
		})
		if err != nil {
			return err
		}
		a.setSession(w, g.Token, g.Device.CookieUntil())
		return ok(w, spec.InviteJoinOutput{SigninOutput: specmap.SigninOutputToSpec(g.Output()), RecoveryCodes: codes})
	})
}
