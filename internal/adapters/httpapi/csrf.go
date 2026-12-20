package httpapi

import (
	"net/http"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/spec"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/weborigin"
)

// safeMethod reports whether a method only reads.
func safeMethod(m string) bool { return m == http.MethodGet || m == http.MethodHead }

// checkOrigin refuses changes a browser sends on another site's behalf
// (R52): a cross-site fetch, or an Origin that isn't this server or one of
// the web app's configured origins (the hosted shape serves the web app from
// its own host). A Bearer token is not sent by browsers on their own, so such
// calls are not checked.
//
// A Bearer token skips the check only on an endpoint that authenticates it:
// on one that needs no credentials (setup, pairing, sign-in) the header
// proves nothing, and another site could add one to get past the check.
func (a *API) checkOrigin(r *http.Request, auth spec.Auth) error {
	if safeMethod(r.Method) || (bearer(r) != "" && auth != spec.AuthNone) {
		return nil
	}
	o := r.Header.Get("Origin")
	if o != "" && slices.Contains(a.d.WebOrigins, o) {
		return nil
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return kernel.Forbidden("requests from other sites are refused").WithFix("use Cadenza from its own address")
	}
	if o != "" && !weborigin.Same(r, o, a.d.SecureCookies) {
		return kernel.Forbidden("requests from other sites are refused").WithFix("use Cadenza from its own address")
	}
	return nil
}

// checkCSRF requires the CSRF header on a change made with the session
// cookie. The value is derived from the session, so another site can
// neither read nor forge it.
func (a *API) checkCSRF(r *http.Request, session string) error {
	if session == "" || safeMethod(r.Method) {
		return nil
	}
	if !kernel.SecretEqual(r.Header.Get(HeaderCSRF), csrfToken(session)) {
		return kernel.Forbidden("this change is missing its CSRF check").WithFix("reload the page and try again")
	}
	return nil
}

// crossSite reports whether a browser sent r from another site: its
// Sec-Fetch-Site says so, or its Origin is not this server's or one of the
// web app's own origins.
func (a *API) crossSite(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return true
	}
	o := r.Header.Get("Origin")
	return o != "" && !slices.Contains(a.d.WebOrigins, o) && !weborigin.Same(r, o, a.d.SecureCookies)
}

// refreshCSRF gives a browser signed in with the cookie its CSRF value if
// it lacks it (sessions from before v0.2).
func (a *API) refreshCSRF(w http.ResponseWriter, r *http.Request) {
	session := a.cookieValue(r, CookieName)
	if session == "" || bearer(r) != "" || a.cookieValue(r, csrfCookie) == csrfToken(session) {
		return
	}
	http.SetCookie(w, a.newCookie(csrfCookie, csrfToken(session), int(accessdomain.WebSessionTTL.Seconds()), false))
}
