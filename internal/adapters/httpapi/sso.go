package httpapi

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

// signinErrorPath is the web app's page that explains a failed sign-in.
const signinErrorPath = "/signin"

// signedInAs is who is signed in with this browser's cookie, or nil: a first
// SSO sign-in from it links to that account.
func (a *API) signedInAs(r *http.Request) *accessdomain.Principal {
	token := a.cookieValue(r, CookieName)
	if token == "" {
		return nil
	}
	p, err := a.d.Access.Authenticate(r.Context(), token)
	if err != nil || !p.Person() {
		return nil
	}
	return p
}

// SSOCallback is where the SSO provider sends the browser back
// (access.SSOCallbackPath). On success the browser gets its session and goes
// where it started; otherwise to the sign-in page with the reason.
func (a *API) SSOCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	if e := q.Get("error"); e != "" {
		a.signinFailed(w, r, kernel.Unauthorized("the provider did not sign you in (%s)", clipText(e, 64)))
		return
	}
	g, next, err := a.d.Signin.SSOFinish(r.Context(), a.client(w, r, false), q.Get("state"), q.Get("code"))
	if err != nil {
		a.signinFailed(w, r, err)
		return
	}
	a.setSession(w, g.Token, g.Device.CookieUntil())
	http.Redirect(w, r, next, http.StatusSeeOther) //nolint:gosec // next is a path on this server (access.safeReturn)
}

func (a *API) signinFailed(w http.ResponseWriter, r *http.Request, err error) {
	var ke *kernel.Error
	msg := "signing in failed"
	if errors.As(err, &ke) && ke.Kind != kernel.KindInternal {
		msg = ke.Msg
	} else {
		tracework.Log(r.Context(), a.d.Log).Error("SSO sign-in failed", "error", err)
	}
	http.Redirect(w, r, signinErrorPath+"?error="+url.QueryEscape(msg), http.StatusSeeOther)
}

func clipText(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
