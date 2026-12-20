package publicpage

import (
	"html/template"
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// fail shows a missing page for anything not found, and logs the rest.
func (p *Pages) fail(w http.ResponseWriter, err error) {
	if kernel.Is(err, kernel.KindNotFound) {
		p.render(w, http.StatusNotFound, view{Title: "Nothing here", Message: "This link doesn't work. It may have been removed."})
		return
	}
	p.d.Log.Error("public page", "error", err)
	p.render(w, http.StatusInternalServerError, view{Title: "Something went wrong", Message: "Try again in a minute."})
}

func (p *Pages) render(w http.ResponseWriter, status int, v view) {
	v.Style = template.CSS(style) //nolint:gosec // a constant, allowed by its hash in the policy
	if v.Title == "" && v.Copy != nil {
		v.Title = v.Copy.Content.Title
	}
	if v.Copy != nil {
		w.Header().Set("Content-Security-Policy", p.copyCSP)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := page.Execute(w, v); err != nil {
		p.d.Log.Debug("writing a public page", "error", err)
	}
}
