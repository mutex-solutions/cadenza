package httpapi

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/mutex-solutions/cadenza/internal/adapters/specmap"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// libraryHandlers serve the owner's library in pages.
func (a *API) libraryHandlers() map[string]handler {
	return map[string]handler{
		"library": func(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) error {
			in, err := libraryQuery(r.URL.Query())
			if err != nil {
				return err
			}
			out, err := a.d.Library.Library(r.Context(), p.Owner, specmap.LibraryQueryFromSpec(in))
			if err != nil {
				return err
			}
			page := specmap.LibraryPageToSpec(out)
			if !shows(r, spec.FeatureTemplates) {
				for i := range page.Items {
					if page.Items[i].Kind == spec.KindPage {
						page.Items[i].Kind = spec.KindPost
					}
				}
			}
			if !shows(r, spec.FeatureDrawings) {
				for i := range page.Items {
					if page.Items[i].Kind == spec.KindDrawing {
						page.Items[i].Kind = spec.KindUpload
					}
				}
			}
			return readingJSON(w, r, page)
		},
	}
}

// libraryQuery reads spec.LibraryQuery from the query string. Flags are on
// when given as 1 or true.
func libraryQuery(v url.Values) (spec.LibraryQuery, error) {
	q := spec.LibraryQuery{Cursor: v.Get("cursor"), Q: v.Get("q"), Who: v.Get("who"), Machine: v.Get("machine"),
		Session: v.Get("session"), Agent: v.Get("agent"), Also: v.Get("also")}
	if s := v.Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			return q, kernel.Invalid("limit %q is not a number", s)
		}
		q.Limit = n
	}
	for name, dst := range map[string]*bool{"need": &q.NeedsYou, "star": &q.Starred, "archived": &q.Archived, "sessions": &q.Sessions,
		"originals": &q.Originals} {
		if s := v.Get(name); s != "" {
			b, err := strconv.ParseBool(s)
			if err != nil {
				return q, kernel.Invalid("%s=%q is not 1, 0, true or false", name, s)
			}
			*dst = b
		}
	}
	return q, nil
}
