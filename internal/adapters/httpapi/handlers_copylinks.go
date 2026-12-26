package httpapi

import (
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// copyLinkHandlers serve copies by link: for their owner, for who accepts
// them, and for the server they came from.
func (a *API) copyLinkHandlers() map[string]handler {
	sh := a.d.Sharing
	return map[string]handler{
		"copy-link-create": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.CopyLinkInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.SentCopyToSpec)(sh.CopyLink(r.Context(), p.Owner, r.PathValue("id"), specmap.CopyLinkInputFromSpec(in))))
		},
		"copy-link-accept": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			var in spec.CopyLinkAcceptInput
			if err := decode(r, &in); err != nil {
				return err
			}
			return respond(w)(specmap.Result(specmap.SharedItemToSpec)(sh.AcceptCopyLink(r.Context(), p.Owner, in.Slug, in.As)))
		},
		"copy-readers": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := sh.CopyReaders(r.Context(), p.Owner, r.PathValue("id"), r.URL.Query().Get("after"))
			return respond(w)(specmap.CopyReadersToSpec(out), err)
		},
		"copy-reader-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sh.TakeOutReader(r.Context(), p.Owner, r.PathValue("id"), r.PathValue("person")))
		},
		"copy-status": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			out, err := sh.ReceiveReaders(r.Context(), hostKeyOf(p), r.PathValue("id"), r.URL.Query().Get("after"))
			return respond(w)(specmap.CopyReadersToSpec(out), err)
		},
		"copy-recipient-remove": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			return done(w, sh.ReceiveTakeOut(r.Context(), hostKeyOf(p), r.PathValue("id"), r.PathValue("person")))
		},
	}
}
