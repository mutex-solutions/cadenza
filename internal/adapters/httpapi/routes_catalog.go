package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/catalogdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// catalogRoutes list, read and add templates.
func (a *API) catalogRoutes() map[string]handler {
	return map[string]handler{
		"templates": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Catalog.List(r.Context(), p.Owner)
			if err != nil {
				return err
			}
			return ok(w, specmap.TemplateListToSpec(out))
		},
		"template": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := a.d.Catalog.Get(r.Context(), p.Owner, r.PathValue("name"))
			if err != nil {
				return err
			}
			return ok(w, specmap.TemplateInfoToSpec(out))
		},
		"add-template": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.MakeTemplateInput
			if err := decode(r, &in); err != nil {
				return err
			}
			source := catalogdomain.SourceOwner
			if p.Role == accessdomain.RoleSession {
				source = catalogdomain.SourceAgent
			}
			out, err := a.d.Catalog.Make(r.Context(), p.Owner, source, in.Definition)
			if err != nil {
				return err
			}
			return writeJSON(w, http.StatusCreated, specmap.MakeTemplateOutputToSpec(out))
		},
	}
}
