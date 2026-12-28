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

// reportsPerMinute is how many reports or counter-notices one address may
// send a minute: enough for a person, little for a script.
const reportsPerMinute = 5

// setup makes the owner on first run once the person accepted the server's
// current terms, and records that they did. The setup token then stops
// working, and this browser is signed in directly: in Local mode a password
// login from another device is refused, so without this a browser that set
// the server up through Docker's port forwarding would be left signed out.
func (a *API) setup(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
	var in spec.SetupInput
	if err := decode(r, &in); err != nil {
		return err
	}
	if a.d.Signin.ClaimByEmail() {
		// Not even the server's own computer sets up a server whose owner
		// address claims it by signing in.
		return access.ErrNoSetup()
	}
	if a.d.Signin.SetupByEmail() {
		if err := a.setupByEmail(w, r, in); err != nil {
			return err
		}
	} else {
		if err := a.d.Access.CheckSetup(in.SetupToken, a.setsUpWithoutToken(r)); err != nil {
			return err
		}
		if err := a.d.Legal.CheckTerms(in.AcceptTerms); err != nil {
			return err
		}
		if err := a.d.Access.Setup(r.Context(), in.Password); err != nil {
			return err
		}
	}
	a.d.Access.EndSetup()
	if err := a.d.Legal.RecordTerms(r.Context(), legal.OwnerSubject); err != nil {
		return err
	}
	g, out, err := a.d.Signin.SetupSession(r.Context(), a.client(w, r, false))
	if err != nil {
		return err
	}
	a.setSession(w, g.Token, g.Device.CookieUntil())
	return ok(w, specmap.SigninOutputToSpec(out))
}

// setupByEmail makes the owner on a server locked to a configured owner
// address: neither the setup token nor the server's own computer is enough,
// only the emailed link, or its code with the attempt it was sent for. The
// owner gets no password. A password sent here is refused rather than
// dropped, so a client never believes it set one. Everything else is checked
// before the link's one-time token is used up, so a mistake does not cost it.
func (a *API) setupByEmail(w http.ResponseWriter, r *http.Request, in spec.SetupInput) error {
	if in.Password != "" {
		return kernel.Invalid("this server's owner has no password: it signs in with an emailed link or a passkey").
			WithFix("send setup without a password")
	}
	if err := a.d.Legal.CheckTerms(in.AcceptTerms); err != nil {
		return err
	}
	var email string
	var err error
	if in.EmailToken != "" {
		email, err = a.d.Signin.TakeSetupEmail(r.Context(), a.client(w, r, false), in.EmailToken)
	} else {
		err = a.withCodeLimit(r, codesPerMinute, func(ctx context.Context) error {
			var err error
			email, err = a.d.Signin.TakeSetupCode(ctx, a.client(w, r, false), in.Attempt, in.EmailCode)
			return err
		})
	}
	if err != nil {
		return err
	}
	return a.d.Access.SetupOwner(r.Context(), email)
}

// setupEmail sends the setup link on a server set up by email.
func (a *API) setupEmail(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
	var in spec.SetupEmailInput
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := a.checkHuman(r, "setup-email", in.Turnstile); err != nil {
		return err
	}
	return respond(w)(specmap.Result(specmap.EmailCodeSentToSpec)(a.d.Signin.SetupEmailLink(r.Context(), a.client(w, r, true), in.Email)))
}

// legalHandlers serve first-run setup with the terms, the public report and
// counter-notice forms, and the owner's decisions on reports.
func (a *API) legalHandlers() map[string]handler {
	return map[string]handler{
		"setup":       a.setup,
		"setup-email": a.setupEmail,
		"report": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.ReportInput
			if err := decode(r, &in); err != nil {
				return err
			}
			if err := a.checkHuman(r, "report", in.Turnstile); err != nil {
				return err
			}
			out, err := a.d.Legal.Report(r.Context(), specmap.ReportInputFromSpec(in))
			if err != nil {
				return err
			}
			return ok(w, specmap.ReportOutputToSpec(out))
		},
		"report-counter": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.CounterInput
			if err := decode(r, &in); err != nil {
				return err
			}
			// A form that was open while the server was updated has no check to send.
			if in.Turnstile != nil {
				if err := a.checkHuman(r, "report-counter", *in.Turnstile); err != nil {
					return err
				}
			}
			out, err := a.d.Legal.Counter(r.Context(), r.PathValue("id"), specmap.CounterInputFromSpec(in))
			if err != nil {
				return err
			}
			return ok(w, specmap.CounterOutputToSpec(out))
		},
		"reports": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			limit, err := queryNumber(r.URL.Query(), "limit")
			if err != nil {
				return err
			}
			out, err := a.d.Legal.ListAs(r.Context(), p.Owner, legal.ReportsQuery{Cursor: r.URL.Query().Get("cursor"), Limit: int(limit)})
			if err != nil {
				return err
			}
			return ok(w, specmap.ReportListToSpec(out))
		},
		"report-view": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Legal.ViewAs(r.Context(), p.Owner, r.PathValue("id"))
			if err != nil {
				return err
			}
			return ok(w, specmap.ReportToSpec(out))
		},
		"report-decide": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.DecideReportInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Legal.DecideAs(r.Context(), p.Owner, r.PathValue("id"), specmap.DecideReportInputFromSpec(in))
			if err != nil {
				return err
			}
			return ok(w, specmap.ReportToSpec(out))
		},
	}
}
