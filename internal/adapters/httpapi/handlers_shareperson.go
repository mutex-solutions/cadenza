package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// setSharePerson changes or removes somebody on one of the caller's own artifacts.
func (a *API) setSharePerson(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
	var in spec.SharePersonInput
	if err := decode(r, &in); err != nil {
		return err
	}
	return respond(w)(specmap.Result(specmap.PersonChangedToSpec)(a.d.Sharing.SetSharePerson(r.Context(), caller(p), r.PathValue("id"), r.PathValue("person"),
		specmap.PersonSetFromSpec(in))))
}

// reportOriginal reports somebody else's artifact to the admins.
func (a *API) reportOriginal(w http.ResponseWriter, r *http.Request, x library.Reach) error {
	var in spec.ShareReportInput
	if err := decode(r, &in); err != nil {
		return err
	}
	return done(w, a.d.Sharing.ReportOriginal(r.Context(), x, in.Reason, in.Version))
}
