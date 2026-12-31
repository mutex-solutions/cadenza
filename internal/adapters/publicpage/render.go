package publicpage

import (
	"io"
	"net/http"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// fail shows a missing page for anything not found, and logs the rest. The
// server's own database being away is a 503 and no fault of the page.
func (p *Pages) fail(w http.ResponseWriter, err error) {
	if kernel.Is(err, kernel.KindNotFound) {
		p.render(w, http.StatusNotFound, view{Title: "Nothing here", Message: "This link doesn't work. It may have been removed."})
		return
	}
	p.render(w, p.failed(w, "public page", err), view{Title: "Something went wrong", Message: "Try again in a minute."})
}

// failed logs why what couldn't be shown, and returns the answer's status.
func (p *Pages) failed(w http.ResponseWriter, what string, err error) int {
	if kernel.DatabaseAway(err) {
		p.logger(w).Warn(what+": the database is away", "error", err)
		return http.StatusServiceUnavailable
	}
	p.logger(w).Error(what, "error", err)
	return http.StatusInternalServerError
}

func (p *Pages) render(w http.ResponseWriter, status int, v view) {
	if v.Title == "" && v.Copy != nil {
		v.Title = v.Copy.Content.Title
	}
	if v.Copy != nil {
		w.Header().Set("Content-Security-Policy", p.copyCSP)
	}
	w.Header().Set("Referrer-Policy", v.referrer())
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	p.written(w, func() error {
		_, err := io.WriteString(w, pageHTML(v))
		return err
	})
}

// renderKept writes a copy's page whose content is drawn already: v is what
// this visitor sees around it.
func (p *Pages) renderKept(w http.ResponseWriter, v view, kept *keptPage) {
	v.Drawn = kept.dark
	w.Header().Set("Content-Security-Policy", p.copyCSP)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	var start, end strings.Builder
	writeStart(&start, v)
	writeEnd(&end, v)
	p.written(w, func() error {
		if _, err := io.WriteString(w, start.String()); err != nil {
			return err
		}
		if err := kept.writeTo(w); err != nil {
			return err
		}
		_, err := io.WriteString(w, end.String())
		return err
	})
}

func (p *Pages) written(w http.ResponseWriter, write func() error) {
	if err := write(); err != nil {
		p.logger(w).Debug("writing a public page", "error", err)
	}
}
