package httpapi

import (
	"context"
	"net/http"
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
