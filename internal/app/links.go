package app

import (
	"net/http"
	"net/url"
	"strings"
	"time"
)

// handleLinks adds the routes that make links work everywhere:
// the old /t/<id> address redirects to /a/<id>, and the well-known files let
// the phone apps open this server's links directly.
func (s *Server) handleLinks(mux *http.ServeMux) {
	mux.HandleFunc("GET /t/{id}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/a/"+url.PathEscape(r.PathValue("id")), http.StatusPermanentRedirect)
	})
	mux.Handle("GET /.well-known/assetlinks.json", wellKnown(s.cfg.Apps.AssetLinks()))
	mux.Handle("GET /.well-known/apple-app-site-association", wellKnown(s.cfg.Apps.AppleAppSiteAssociation()))
	mux.Handle("GET /.well-known/security.txt", securityTxt(s.cfg.Hosted.SecurityContact, s.cfg.PublicURL))
}

// securityTxt serves RFC 9116's security.txt, or 404 without a contact. Its
// expiry moves with the clock: the contact is the operator's setting, so
// the file is current for as long as the server runs.
func securityTxt(contact, publicURL string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if contact == "" {
			http.NotFound(w, r)
			return
		}
		expires := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, 180)
		body := "Contact: " + contact + "\n" +
			"Expires: " + expires.Format(time.RFC3339) + "\n" +
			"Preferred-Languages: en\n"
		if publicURL != "" {
			body += "Canonical: " + strings.TrimRight(publicURL, "/") + "/.well-known/security.txt\n"
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write([]byte(body))
	})
}

// wellKnown serves a fixed JSON file, or 404 when it isn't configured.
func wellKnown(body []byte) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if body == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(body)
	})
}

// publicHost is host[:port] of the public URL, which links on this server use.
func (c Config) publicHost() string {
	u, err := url.Parse(c.PublicURL)
	if err != nil {
		return ""
	}
	return u.Host
}

func lowerList(items []string) []string {
	for i := range items {
		items[i] = strings.ToLower(items[i])
	}
	return items
}

// splitList reads a comma-separated setting, dropping empty items.
func splitList(v string) []string {
	var out []string
	for _, item := range strings.Split(v, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}
