package app

import (
	"html"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/diskblob"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
)

// corsMaxAge is how long, in seconds, a browser may reuse a preflight answer.
const corsMaxAge = "600"

// crossOrigin lets the configured web origins call the API with cookies
// (split mode), and any web app call it with a Bearer token, never
// with cookies (a web app with several servers). On a split server it also
// refuses writes from any other origin that a browser names unless they
// carry a Bearer token: sites under the same parent domain count as the same
// site, so SameSite cookies alone would let them write.
type crossOrigin struct {
	own     string
	allowed []string
	next    http.Handler
}

func (s *Server) crossOrigin(next http.Handler) http.Handler {
	return &crossOrigin{own: origin(s.cfg.PublicURL), allowed: s.cfg.WebOrigins(), next: next}
}

// tokenOnly reports whether a request from another web app may be read
// there: it carries a Bearer token (cookies are never allowed), or it is a
// call that needs no credentials at all (redeeming or renewing an app's
// sign-in, the version, a signed file).
func tokenOnly(r *http.Request) bool {
	if strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		return true
	}
	switch r.URL.Path {
	case "/api/v1/auth/app/token", "/api/v1/version":
		return true
	}
	// Signed files: their URL's signature is the credential, for reading and
	// for the upload a web app with several servers makes (never a cookie).
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodPut:
		return strings.HasPrefix(r.URL.Path, diskblob.PathPrefix)
	}
	return false
}

// tokenHeaders are the request headers a web app calling with a token may
// send.
var tokenHeaders = "Content-Type, Authorization, Last-Event-ID, " + spec.HeaderRequestID + ", " + spec.HeaderAppShows + ", x-amz-checksum-sha256"

// exposed are the response headers a web app on another origin may read.
var exposed = strings.Join([]string{spec.HeaderRequestID, spec.HeaderServerVersion, spec.HeaderMinCLIVersion,
	spec.HeaderMinAppVersion, "Retry-After", "Date", spec.HeaderAfter}, ", ")

// serveTokenCORS answers another web app: a preflight is allowed for token
// headers (it carries no credentials of its own), and a request is readable
// only when tokenOnly; never with credentials.
func (c *crossOrigin) serveTokenCORS(w http.ResponseWriter, r *http.Request, o string) {
	h := w.Header()
	if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
		h.Set("Access-Control-Allow-Origin", o)
		h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
		h.Set("Access-Control-Allow-Headers", tokenHeaders)
		h.Set("Access-Control-Max-Age", corsMaxAge)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if !tokenOnly(r) {
		if len(c.allowed) > 0 && r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "this origin may not call the Cadenza API", http.StatusForbidden)
			return
		}
		c.next.ServeHTTP(w, r)
		return
	}
	h.Set("Access-Control-Allow-Origin", o)
	h.Set("Access-Control-Expose-Headers", exposed)
	c.next.ServeHTTP(w, r)
}

func (c *crossOrigin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !apiPath(r.URL.Path) {
		c.next.ServeHTTP(w, r)
		return
	}
	// The answer depends on Origin, also when there is none: a file an <img>
	// loaded (no Origin, no CORS headers) and cached must not be reused for
	// the web app's fetch of the same address, which needs them.
	w.Header().Add("Vary", "Origin")
	o := r.Header.Get("Origin")
	if o == "" || o == c.own {
		c.next.ServeHTTP(w, r)
		return
	}
	if !slices.Contains(c.allowed, o) {
		c.serveTokenCORS(w, r, o)
		return
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", o)
	h.Set("Access-Control-Allow-Credentials", "true")
	if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
		h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
		h.Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Last-Event-ID, "+spec.HeaderRequestID+", "+spec.HeaderAppShows+
			", "+httpapi.HeaderCSRF+", x-amz-checksum-sha256")
		h.Set("Access-Control-Max-Age", corsMaxAge)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	h.Set("Access-Control-Expose-Headers", exposed)
	c.next.ServeHTTP(w, r)
}

// apiPath reports whether a path is the API or files served from disk: the
// parts a web app on another origin calls.
func apiPath(p string) bool {
	return strings.HasPrefix(p, "/api/v1/") || strings.HasPrefix(p, diskblob.PathPrefix)
}

// takedowns answers 451 for content a report took down, and for everything
// under it. While the report accepts one, the page links to the
// counter-notice form for the person who posted it.
func takedowns(l *legal.Service, webURL string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t, down := l.Disabled(r.URL.Path)
		if !down || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			next.ServeHTTP(w, r)
			return
		}
		counter := html.EscapeString(webURL + "/report/counter?id=" + url.QueryEscape(t.ReportID))
		then := ` and stays down.`
		switch {
		case t.TakesCounter():
			then = `. If you posted it and think this is a mistake, <a href="` + counter + `">send a counter-notice</a>.`
		case t.Status == legal.ReportCountered:
			then = `. A counter-notice was sent.`
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusUnavailableForLegalReasons)
		// Other servers, older ones too, know a takedown by the form's address
		// in the page (hostclient.CheckLink), so it is there when no link is.
		_, _ = w.Write([]byte(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">` +
			`<meta name="color-scheme" content="light dark"><meta name="robots" content="noindex">` +
			`<meta name="cadenza-takedown" content="` + counter + `"><title>Taken down</title>` +
			`<body style="font-family:system-ui;max-width:40rem;margin:4rem auto;padding:0 1rem"><h1>This content was taken down</h1>` +
			`<p>It was removed after a report (` + html.EscapeString(t.ReportID) + `)` + then + `</p></body>`))
	})
}

// toWebApp sends browsers that open the API's address to the same path on
// the web app (split mode); the API itself never comes here.
func toWebApp(webURL string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		http.Redirect(w, r, webURL+r.URL.RequestURI(), http.StatusFound) //nolint:gosec // the host is always the configured web app's; only the path and query come from the request
	})
}
