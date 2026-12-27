package publicpage

import (
	"net/http"
	"net/url"
	"strings"
)

// redirect sends the browser to a file's signed link. The link comes from
// file storage, never from the request, but it is checked all the same:
// anything not on this server or object storage is refused, so a page here
// can never send a reader elsewhere.
func (p *Pages) redirect(w http.ResponseWriter, target string) {
	u, ok := p.allowed(target)
	if !ok {
		p.logger(w).Error("public page file: refused a redirect", "host", hostOf(target))
		http.Error(w, "something went wrong", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Location", u.String())
	w.WriteHeader(http.StatusFound)
}

// allowed parses target and reports whether its origin is one of the file
// origins: exactly, or as a subdomain of a scheme://*.host entry.
func (p *Pages) allowed(target string) (*url.URL, bool) {
	u, err := url.Parse(target)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return nil, false
	}
	origin := u.Scheme + "://" + u.Host
	for _, o := range p.d.FileOrigins {
		if o == origin {
			return u, true
		}
		if scheme, wild, ok := strings.Cut(o, "://*."); ok && scheme == u.Scheme && strings.HasSuffix(u.Host, "."+wild) {
			return u, true
		}
	}
	return nil, false
}

// hostOf is a URL's host for the log, without its signed query.
func hostOf(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		return u.Host
	}
	return ""
}
