package publicpage

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// accountInviteForm shows an account invitation and a CSRF-protected form
// that emails a sign-in link to the invited address.
func (p *Pages) accountInviteForm(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.PathValue("token"))
	stop := stopInvitesPath(token)
	inv, err := p.d.Accounts.CheckInvite(r.Context(), token)
	if kernel.Is(err, kernel.KindNotFound) {
		p.accountInviteOver(w, err, stop)
		return
	}
	if err != nil {
		p.fail(w, err)
		return
	}
	role := inv.Role
	if role == "" {
		role = "member"
	}
	expires := time.UnixMilli(inv.ExpiresAt).UTC().Format("2 January 2006 UTC")
	p.signinBinding(w, r) // before the press, so that two presses at once come from one browser
	f := &form{Action: "/invite/accept", Token: token, CSRF: p.formToken(w, r), Button: "Email me a sign-in link"}
	if key := p.humanSiteKey(); key != "" {
		f.TurnstileKey, f.TurnstileAction = key, inviteAction
		w.Header().Set("Content-Security-Policy", p.humanCSP)
	}
	p.render(w, http.StatusOK, view{
		Title: "Join Cadenza",
		Message: fmt.Sprintf("%s invited you to Cadenza on this server as %s. This invite is for %s and expires on %s. "+
			"We'll email a sign-in link to that address; open it in this browser to make your account.", inv.InvitedBy, role, inv.Email, expires),
		Form: f, Stop: stop,
	})
}

// accountInviteAccept starts the invite sign-up: the emailed link proves the
// invited address, then creates the account and signs the browser in.
func (p *Pages) accountInviteAccept(w http.ResponseWriter, r *http.Request) {
	token, ok := p.token(w, r)
	if !ok {
		return
	}
	ip := p.clientIP(r)
	if wait := p.invites.wait(ip, p.now()); wait > 0 {
		p.tooMany(w, wait, "Try again in %d s, then open the invite again.")
		return
	}
	if key := p.humanSiteKey(); key != "" {
		// The widget adds its token to the form as cf-turnstile-response.
		if err := p.d.Human.Check(r.Context(), r.PostFormValue("cf-turnstile-response"), ip, inviteAction); err != nil {
			p.humanFailed(w, err)
			return
		}
	}
	client := access.Client{IP: ip, UserAgent: r.UserAgent(), Binding: p.signinBinding(w, r)}
	if err := p.d.Signin.InviteEmailLink(r.Context(), client, token); err != nil {
		if kernel.HasReason(err, kernel.ReasonUsed) {
			p.accountInviteOver(w, err, stopInvitesPath(token))
			return
		}
		if kernel.Is(err, kernel.KindNotFound) || kernel.DatabaseAway(err) {
			p.fail(w, err)
			return
		}
		p.logger(w).Warn("account invite sign-up", "error", err)
		message := "We couldn't send a sign-in link. Ask the server's admin to check email delivery."
		if kernel.Is(err, kernel.KindForbidden) {
			message = "Email sign-in is off. Ask the server's admin to turn on Email code."
		}
		p.render(w, http.StatusBadRequest, view{Title: "Couldn't send the link", Message: message})
		return
	}
	// A page of its own: loading it again doesn't ask for another email.
	w.Header().Set("Location", "/invite/sent")
	w.WriteHeader(http.StatusSeeOther)
}

func stopInvitesPath(token string) string { return "/invites/stop?token=" + url.QueryEscape(token) }

// accountInviteOver is the page of an invite that works no more: whoever
// joined with it signs in. The email said its link stops invites, and one that
// ran out can still.
func (p *Pages) accountInviteOver(w http.ResponseWriter, err error, stop string) {
	next := "Ask whoever invited you for a new one."
	if kernel.HasReason(err, kernel.ReasonUsed) {
		next = "If you already joined, sign in."
	}
	p.render(w, http.StatusNotFound, view{Title: "This invite doesn't work any more",
		Message: "It was used or cancelled, or it ran out. " + next,
		Link:    &link{Href: "/signin", Text: "Sign in", Button: true}, Stop: stop})
}

func (p *Pages) accountInviteSent(w http.ResponseWriter, _ *http.Request) {
	p.render(w, http.StatusOK, view{
		Title:   "Check your email",
		Message: "If this invite is still open, we sent a sign-in link to the address it was for. Open it in this browser within 10 minutes to finish making your account.",
	})
}

// signinCookieName is the API's browser-binding cookie name with the same
// __Host- rule the API uses over HTTPS.
func (p *Pages) signinCookieName() string {
	return p.hostCookie(p.d.SigninCookie, "cadenza_signin")
}

// sessionCookieName is the API's session cookie name, by the same rule:
// over HTTPS only the __Host- name, as the API reads it.
func (p *Pages) sessionCookieName() string {
	return p.hostCookie(p.d.Cookie, "cadenza_session")
}

// hostCookie is base (or def when unset) with the __Host- prefix over HTTPS.
func (p *Pages) hostCookie(base, def string) string {
	if base == "" {
		base = def
	}
	if p.d.SecureCookies {
		return "__Host-" + base
	}
	return base
}

// signinBinding returns this browser's binding value, setting a cookie for
// it if it has none. The emailed link finishes only in the same browser.
func (p *Pages) signinBinding(w http.ResponseWriter, r *http.Request) string {
	name := p.signinCookieName()
	token := kernel.NewSecret("")
	if c, err := r.Cookie(name); err == nil && c.Value != "" {
		token = c.Value // set again below, so it outlives the link it starts now
	}
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure follows the server's TLS setting
		Name: name, Value: token, Path: "/", MaxAge: int((15 * time.Minute) / time.Second), HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: p.d.SecureCookies,
	})
	return token
}
