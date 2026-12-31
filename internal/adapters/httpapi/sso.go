package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"regexp"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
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
// where it started; otherwise to the sign-in page with the reason: a
// code, never words, as anyone can write a link. A refused Google account's
// company domain goes along, for the page to check and show.
func (a *API) SSOCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	if e := q.Get("error"); e != "" {
		if !errorCode.MatchString(e) {
			e = "no error code"
		}
		a.signinFailed(w, r, kernel.Unauthorized("the provider did not sign you in (%s)", e).WithReason(kernel.ReasonSSORefused))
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

// errorCode is a provider's code for a failed sign-in, such as access_denied.
// Anything else in its place is somebody's own words.
var errorCode = regexp.MustCompile(`^[a-z_]{1,64}$`)

func (a *API) signinFailed(w http.ResponseWriter, r *http.Request, err error) {
	if kernel.Is(err, kernel.KindInternal) {
		a.d.Log.ErrorContext(r.Context(), "SSO sign-in failed", "error", err)
	} else {
		a.d.Log.InfoContext(r.Context(), "SSO sign-in failed", "error", err)
	}
	code := "failed"
	var ke *kernel.Error
	if errors.As(err, &ke) && ke.Reason != "" {
		code = ke.Reason
	}
	to := signinErrorPath + "?error=" + url.QueryEscape(code)
	if refused, ok := errors.AsType[*access.NotCompanyError](err); ok && refused.HostedDomain != "" {
		to += "&company=" + url.QueryEscape(kernel.ClipChars(refused.HostedDomain, 100))
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}
