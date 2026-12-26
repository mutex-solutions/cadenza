package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// pageHandlers serve what an owner sets on a public page, and what its host
// is able to do.
func (a *API) pageHandlers() map[string]handler {
	sh := a.d.Sharing
	return map[string]handler{
		"share-host-can": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := sh.HostCan(r.Context(), p.Owner, r.PathValue("id"))
			return respond(w)(spec.ShareHostCan(out), err)
		},
		"copy-set": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.CopySetInput
			if err := decode(r, &in); err != nil {
				return err
			}
			out, err := sh.SetPage(r.Context(), p.Owner, r.PathValue("id"), specmap.CopySetInputFromSpec(in))
			return respond(w)(specmap.SentCopyToSpec(out), err)
		},
		"copy-renew": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.CopyRenewInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.SentCopyToSpec)(sh.RenewPage(r.Context(), p.Owner, r.PathValue("id"), in.Link)))
		},
		"publish-tell": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.PageTellInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.PageToldToSpec)(sh.TellPage(r.Context(), p.Owner, r.PathValue("id"), specmap.PageTellInputFromSpec(in))))
		},
	}
}
