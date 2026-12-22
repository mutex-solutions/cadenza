package publicpage

import (
	"io"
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
	if v.Title == "" && v.Copy != nil {
		v.Title = v.Copy.Content.Title
	}
	if v.Copy != nil {
		w.Header().Set("Content-Security-Policy", p.copyCSP)
	}
	page, err := pageHTML(v)
	if err != nil {
		p.d.Log.Error("public page", "error", err)
		http.Error(w, "Something went wrong. Try again in a minute.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if _, err := io.WriteString(w, page); err != nil { //nolint:gosec // pageHTML escapes every value
		p.d.Log.Debug("writing a public page", "error", err)
	}
}
