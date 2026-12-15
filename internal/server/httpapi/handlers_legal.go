package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/access"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// reportsPerMinute is how many reports or counter-notices one address may
// send a minute: enough for a person, little for a script.
const reportsPerMinute = 5

// legalHandlers serve the public report and counter-notice forms and the
// owner's decisions on them.
func (a *API) legalHandlers() map[string]handler {
	return map[string]handler{
		"report": func(w http.ResponseWriter, r *http.Request, _ *access.Principal) error {
			var in spec.ReportInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Legal.Report(r.Context(), in)
			if err != nil {
				return err
			}
			return ok(w, out)
		},
		"report-counter": func(w http.ResponseWriter, r *http.Request, _ *access.Principal) error {
			var in spec.CounterInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Legal.Counter(r.Context(), r.PathValue("id"), in)
			if err != nil {
				return err
			}
			return ok(w, out)
		},
		"reports": func(w http.ResponseWriter, r *http.Request, _ *access.Principal) error {
			out, err := a.d.Legal.List(r.Context())
			if err != nil {
				return err
			}
			return ok(w, out)
		},
		"report-decide": func(w http.ResponseWriter, r *http.Request, _ *access.Principal) error {
			var in spec.DecideReportInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := a.d.Legal.Decide(r.Context(), r.PathValue("id"), in)
			if err != nil {
				return err
			}
			return ok(w, out)
		},
	}
}
