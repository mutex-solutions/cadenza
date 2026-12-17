package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// reportsPerMinute is how many reports or counter-notices one address may
// send a minute: enough for a person, little for a script.
const reportsPerMinute = 5

// setup sets the owner password on first run, once the person accepted the
// server's current terms (when it has terms), and records that they did. The
// setup token then stops working, and this browser is signed in directly: in
// Local mode a password login from another device is refused, so without
// this a browser that set the server up through Docker's port forwarding
// would be left signed out.
func (a *API) setup(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
	var in spec.SetupInput
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := a.d.Access.CheckSetup(in.SetupToken, loopback(r)); err != nil {
		return err
	}
	if err := a.d.Legal.CheckTerms(in.AcceptTerms); err != nil {
		return err
	}
	if err := a.d.Access.Setup(r.Context(), in.Password); err != nil {
		return err
	}
	a.d.Access.EndSetup()
	if err := a.d.Legal.RecordTerms(r.Context(), legal.OwnerSubject); err != nil {
		return err
	}
	g, out, err := a.d.Signin.SetupSession(r.Context(), a.client(w, r, false))
	if err != nil {
		return err
	}
	a.setSession(w, g.Token, g.Device.ExpiresAt)
	return ok(w, specmap.SigninOutputToSpec(out))
}

// legalHandlers serve first-run setup with the terms, the public report and
// counter-notice forms, and the owner's decisions on reports.
func (a *API) legalHandlers() map[string]handler {
	return map[string]handler{
		"setup": a.setup,
		"report": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.ReportInput
			if err := decode(r, &in); err != nil {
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
			out, err := a.d.Legal.Counter(r.Context(), r.PathValue("id"), specmap.CounterInputFromSpec(in))
			if err != nil {
				return err
			}
			return ok(w, specmap.CounterOutputToSpec(out))
		},
		"reports": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			out, err := a.d.Legal.List(r.Context())
			if err != nil {
				return err
			}
			return ok(w, specmap.ReportListToSpec(out))
		},
		"report-decide": func(w http.ResponseWriter, r *http.Request, _ *accessdomain.Principal) error {
			var in spec.DecideReportInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Legal.Decide(r.Context(), r.PathValue("id"), specmap.DecideReportInputFromSpec(in))
			if err != nil {
				return err
			}
			return ok(w, specmap.ReportToSpec(out))
		},
	}
}
