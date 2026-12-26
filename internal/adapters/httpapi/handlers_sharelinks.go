package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// shareLinkHandlers serve links to an artifact: for its owner, and for who
// opens one.
func (a *API) shareLinkHandlers() map[string]handler {
	sh := a.d.Sharing
	link, item := specmap.Result(specmap.ShareLinkToSpec), specmap.Result(specmap.SharedItemToSpec)
	return map[string]handler{
		"share-link-create": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ShareLinkInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(link(sh.MakeShareLink(r.Context(), p.Owner, r.PathValue("id"), specmap.ShareLinkInputFromSpec(in))))
		},
		"share-link-set": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ShareLinkSetInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(link(sh.SetShareLink(r.Context(), p.Owner, r.PathValue("id"), specmap.ShareLinkSetFromSpec(in))))
		},
		"share-link-renew": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ShareLinkRenewInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(link(sh.RenewShareLink(r.Context(), p.Owner, r.PathValue("id"), in.Address)))
		},
		"share-link-address": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return respond(w)(link(sh.ShareLinkAddress(r.Context(), p.Owner, r.PathValue("id"))))
		},
		"share-link-delete": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sh.DeleteShareLink(r.Context(), p.Owner, r.PathValue("id")))
		},
		"share-link-look": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ShareLinkTokenInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(item(sh.LookShareLink(r.Context(), p.Owner, in.Token)))
		},
		"share-link-accept": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.ShareLinkTokenInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(item(sh.AcceptShareLink(r.Context(), p.Owner, in.Token, in.As)))
		},
	}
}
