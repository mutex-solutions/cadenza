package httpapi

import (
	"context"
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// HumanCheck checks the proof a person sent a public form (Cloudflare
// Turnstile). SiteKey is "" when it is off.
type HumanCheck interface {
	SiteKey() string
	Check(ctx context.Context, token, remoteIP, action string) error
}

// humanChecked are the only calls a human check guards, with the action the
// web app's widget names: unauthenticated forms a person fills in. Never a
// signed-in call, an agent's, the CLI's or MCP; the phone app's requests
// skip it and get stricter limits instead.
var humanChecked = map[string]string{
	"email-link":  "email",
	"setup-email": "setup",
	"report":      "report",
}

// appOnly refuses a request for the phone app's emailed code that a browser
// sent: browsers send Origin or Sec-Fetch-Mode with every fetch and can't
// leave them out, the app sends neither. This keeps the web app's own
// visitors, and pages in their browsers, on the human-checked path. A
// script outside any browser can still pass as the app: that is the
// accepted risk of exempting the app, which its stricter limits bound
// (App Attest and Play Integrity are the planned follow-up).
func (a *API) appOnly(r *http.Request) error {
	if r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Mode") != "" {
		return kernel.Forbidden("this way to sign in is for the Cadenza app").WithFix("use the sign-in page in the browser")
	}
	return nil
}

// humanSiteKey is the site key the web app shows the widget with, or ""
// when the check is off: not configured, or the server is in Local mode.
func (a *API) humanSiteKey() string {
	if a.d.Human == nil || (a.d.Accounts != nil && !a.d.Accounts.Public()) {
		return ""
	}
	return a.d.Human.SiteKey()
}

// checkHuman checks a guarded call's token, when the check is on.
func (a *API) checkHuman(r *http.Request, endpoint, token string) error {
	if a.humanSiteKey() == "" {
		return nil
	}
	return a.d.Human.Check(r.Context(), token, clientIP(r, a.d.TrustedProxies), humanChecked[endpoint])
}
