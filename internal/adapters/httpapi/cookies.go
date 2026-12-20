package httpapi

import (
	"net/http"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// Browser cookies (R52). Over HTTPS each name gets the __Host- prefix: the
// browser then only accepts it Secure, for this host, on every path.
const (
	// CookieName holds a browser's session token (HttpOnly).
	CookieName = "cadenza_session"
	// csrfCookie holds the value the web app echoes in HeaderCSRF; scripts
	// on this site can read it, other sites can't.
	csrfCookie = "cadenza_csrf"
	// BindingCookieName ties a sign-in started in this browser (email link,
	// SSO) to it (HttpOnly). The public invite page sets the same cookie so
	// its emailed link finishes in that browser.
	BindingCookieName = "cadenza_signin"
	// HeaderCSRF must carry the csrf cookie's value on every change made
	// with the session cookie.
	HeaderCSRF  = "X-Cadenza-CSRF"
	bindingLife = 15 * time.Minute
)

// name is a cookie's name on this server.
func (a *API) name(base string) string {
	if a.d.SecureCookies {
		return "__Host-" + base
	}
	return base
}

// cookieValue reads a cookie by its name on this server, or "". Over HTTPS
// only the __Host- name is accepted; the unprefixed v0.1 session name is
// never read.
func (a *API) cookieValue(r *http.Request, base string) string {
	if c, err := r.Cookie(a.name(base)); err == nil {
		return c.Value
	}
	return ""
}

// credential is the token a request came with: its Bearer token, else its
// session cookie.
func (a *API) credential(r *http.Request) string {
	if token := bearer(r); token != "" {
		return token
	}
	return a.cookieValue(r, CookieName)
}

func (a *API) newCookie(base, value string, maxAge int, httpOnly bool) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // Secure follows the server's TLS setting (SecureCookies)
		Name: a.name(base), Value: value, Path: "/", MaxAge: maxAge, HttpOnly: httpOnly,
		Secure: a.d.SecureCookies, SameSite: http.SameSiteLaxMode}
}

// setSession gives the browser its session and the matching CSRF value.
func (a *API) setSession(w http.ResponseWriter, token string, expires time.Time) {
	age := int(expires.Sub(a.d.Clock.Now()) / time.Second)
	http.SetCookie(w, a.newCookie(CookieName, token, age, true))
	http.SetCookie(w, a.newCookie(csrfCookie, csrfToken(token), age, false))
}

// renewCookie sets the session cookie again when this request renewed a
// browser's session, so the cookie lasts as long as the session.
func (a *API) renewCookie(w http.ResponseWriter, r *http.Request, p *accessdomain.Principal) {
	if p == nil || p.CookieUntil.IsZero() || bearer(r) != "" {
		return
	}
	if session := a.cookieValue(r, CookieName); session != "" {
		a.setSession(w, session, p.CookieUntil)
	}
}

// clearSession removes the session and CSRF cookies.
func (a *API) clearSession(w http.ResponseWriter) {
	http.SetCookie(w, a.newCookie(CookieName, "", -1, true))
	http.SetCookie(w, a.newCookie(csrfCookie, "", -1, false))
}

// binding returns the browser's sign-in cookie, setting a new one if it has
// none. It is set again every time, so it always outlives the sign-in step it
// starts now.
func (a *API) binding(w http.ResponseWriter, r *http.Request) string {
	v := a.cookieValue(r, BindingCookieName)
	if v == "" {
		v = kernel.NewSecret("")
	}
	http.SetCookie(w, a.newCookie(BindingCookieName, v, int(bindingLife/time.Second), true))
	return v
}

// csrfToken is derived from the session token, so only someone who can read
// this site's cookies can send it, and it changes with every new session.
func csrfToken(session string) string {
	return kernel.HashSecret("csrf:" + session)[:32]
}

// client describes the caller of a sign-in call.
func (a *API) client(w http.ResponseWriter, r *http.Request, bind bool) access.Client {
	c := access.Client{IP: clientIP(r, a.d.TrustedProxies), UserAgent: r.UserAgent(), OldToken: a.cookieValue(r, CookieName),
		Loopback: loopback(r) && !a.crossSite(r)}
	if bind {
		c.Binding = a.binding(w, r)
	} else {
		c.Binding = a.cookieValue(r, BindingCookieName)
	}
	return c
}
