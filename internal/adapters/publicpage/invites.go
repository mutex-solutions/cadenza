package publicpage

import (
	"cmp"
	"net/http"
	"net/url"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/weborigin"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

const maxForm = 4 << 10

// inviteCSRFCookie holds the token the invite forms' hidden field echoes.
const inviteCSRFCookie = "cadenza_invite_csrf"

func (p *Pages) stopForm(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	p.render(w, http.StatusOK, view{Title: "Stop all invites to this address", Message: "Nobody on this server will be able to " +
		"invite this email address again.", Form: &form{Action: "/invites/stop", Token: token, CSRF: p.formToken(w, r), Button: "Stop all invites"}})
}

// stop ends all invites to the address an invite of either kind was sent to:
// to make an account, or to collect something shared.
func (p *Pages) stop(w http.ResponseWriter, r *http.Request) {
	token, ok := p.token(w, r)
	if !ok {
		return
	}
	if wait := p.stops.wait(p.clientIP(r), p.now()); wait > 0 {
		p.tooMany(w, wait, "Try again in %d s, then open the link again.")
		return
	}
	stop := p.d.Sharing.StopInvites
	if strings.HasPrefix(token, account.PrefixInvite) {
		stop = p.d.Accounts.StopInvites
	}
	if err := stop(r.Context(), token); err != nil {
		p.fail(w, err)
		return
	}
	p.render(w, http.StatusOK, view{Title: "Invites stopped", Message: "This address won't get invites from this server again."})
}

// inviteForm is the page at the link in an invitation email. Signed out it
// leads to the sign-in page, and from there back to itself.
func (p *Pages) inviteForm(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	viewer, signedIn := p.viewer(r.Context(), r)
	inv, err := p.d.Sharing.LookInvite(r.Context(), viewer, token)
	if err != nil {
		p.noInvite(w, err)
		return
	}
	who, meta := sharer(inv.From)
	v := view{Title: who + " shared something with you", Meta: meta, Message: "Get it, and then decide whether to open it."}
	switch {
	case kernel.Is(signedIn, kernel.KindUnauthorized):
		v.Message = "Sign in with the email this was sent to. Then you decide whether to open it."
		p.signInTo(r, &v, invitePath(token))
	case signedIn != nil:
		p.fail(w, signedIn)
		return
	default:
		v.Form = &form{Action: "/invites/claim", Token: token, CSRF: p.formToken(w, r), Button: "Get it"}
	}
	v.Message += " The invitation expires on " + inv.Expires.UTC().Format("2 January 2006 UTC") + "."
	p.render(w, http.StatusOK, v)
}

// noInvite says why an invitation can't be collected.
func (p *Pages) noInvite(w http.ResponseWriter, err error) {
	if kernel.HasReason(err, kernel.ReasonExpired) {
		p.render(w, http.StatusGone, view{Title: "This invitation expired", Message: "Ask the sender for a new one."})
		return
	}
	p.fail(w, err)
}

// invitePath is an invitation's page here. Its secret can come from a form, so
// it is escaped: it never makes another path.
func invitePath(token string) string { return "/invites/" + url.PathEscape(token) }

// signInTo gives v the button to the sign-in page that comes back to path, which
// may hold a secret. The button sends no Referer (page.go), the web app sends
// none either, and the request log has routes only. It promises an account only
// where signing in makes one.
func (p *Pages) signInTo(r *http.Request, v *view, path string) {
	v.Link = &link{Href: "/signin?return=" + url.QueryEscape(path), Text: "Sign in or create an account", Button: true}
	if p.d.Signin == nil {
		return
	}
	join, err := p.d.Signin.NewcomersCanJoin(r.Context())
	if err != nil {
		p.d.Log.ErrorContext(r.Context(), "whether newcomers can join", "error", err)
	}
	if !join {
		v.Link.Text = "Sign in"
		v.Newcomer = "New here? Ask this server's admin to invite you."
	}
}

// signInAgain is for a session that ended before the button at path was pressed.
func (p *Pages) signInAgain(w http.ResponseWriter, r *http.Request, path string) {
	v := view{Title: "Sign in first", Message: "Then you come back here."}
	p.signInTo(r, &v, path)
	p.render(w, http.StatusUnauthorized, v)
}

func (p *Pages) claim(w http.ResponseWriter, r *http.Request) {
	token, ok := p.token(w, r)
	if !ok {
		return
	}
	viewer, err := p.viewer(r.Context(), r)
	if kernel.Is(err, kernel.KindUnauthorized) {
		p.signInAgain(w, r, invitePath(token))
		return
	}
	if err != nil {
		p.fail(w, err)
		return
	}
	_, err = p.d.Sharing.ClaimInvite(r.Context(), viewer, token)
	switch {
	case kernel.HasReason(err, kernel.ReasonOtherAddress):
		p.otherAddress(w, r, viewer, invitePath(token))
		return
	case err != nil:
		p.noInvite(w, err)
		return
	}
	// Not the library: a page is listed under Shared with you only.
	w.Header().Set("Location", "/shared")
	w.WriteHeader(http.StatusSeeOther)
}

// otherAddress says that the invitation at path went to another email than
// viewer's, who is signed in, and what they can do. It doesn't name the other
// one: a forwarded link tells nobody whose it was.
func (p *Pages) otherAddress(w http.ResponseWriter, r *http.Request, viewer kernel.OwnerID, path string) {
	handle, email, err := p.d.Sharing.SignedInAs(r.Context(), viewer)
	if err != nil {
		p.fail(w, err)
		return
	}
	who := "You are signed in"
	switch {
	case handle != "" && email != "":
		who += " as @" + handle + ", with " + email
	case handle != "" || email != "":
		who += " as " + cmp.Or(email, "@"+handle)
	}
	change := "Change my email"
	if email == "" {
		change = "Add my email"
	}
	app := strings.TrimRight(p.d.AppURL, "/")
	p.render(w, http.StatusForbidden, view{Title: "This invitation is for another email",
		Message: who + ". Use the account with the email it was sent to. Or give this account that email, then open the invitation again.",
		// The web app asks before it signs anybody out (OtherAccount.tsx).
		Link: &link{Href: "/signin?other=1&return=" + url.QueryEscape(path), Text: "Use another account", Button: true},
		Or:   &link{Href: app + "/settings/account", Text: change}})
}

// token reads the invite secret from a form posted from this server's own
// page, with the CSRF token that page gave the browser: a form posted from
// another site is refused, as the cookie would otherwise act for the reader.
func (p *Pages) token(w http.ResponseWriter, r *http.Request) (string, bool) {
	if !p.sameOrigin(r) {
		p.render(w, http.StatusForbidden, view{Title: "That didn't work", Message: "Open the link from the email again."})
		return "", false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxForm)
	if err := r.ParseForm(); err != nil {
		p.render(w, http.StatusBadRequest, view{Title: "That didn't work", Message: "Open the link from the email again."})
		return "", false
	}
	if !p.validFormToken(r) {
		p.render(w, http.StatusForbidden, view{Title: "That didn't work", Message: "Open the link from the email again."})
		return "", false
	}
	return strings.TrimSpace(r.PostForm.Get("token")), true
}

// formToken returns the browser's invite form token, giving it one if it has
// none. The hidden field and this HttpOnly cookie must match on the post.
func (p *Pages) formToken(w http.ResponseWriter, r *http.Request) string {
	name := p.csrfCookieName()
	if c, err := r.Cookie(name); err == nil && c.Value != "" {
		return c.Value
	}
	token := kernel.NewSecret("")
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure follows the server's TLS setting
		Name: name, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: p.d.SecureCookies,
	})
	return token
}

func (p *Pages) csrfCookieName() string {
	if p.d.SecureCookies {
		return "__Host-" + inviteCSRFCookie
	}
	return inviteCSRFCookie
}

func (p *Pages) validFormToken(r *http.Request) bool {
	c, err := r.Cookie(p.csrfCookieName())
	if err != nil || c.Value == "" {
		return false
	}
	field := strings.TrimSpace(r.PostForm.Get("csrf"))
	return field != "" && kernel.SecretEqual(c.Value, field)
}

// sameOrigin reports whether a form post came from this server's own
// origin. Browsers send Origin on every POST; a request without one is not
// a browser's. A browser sends "Origin: null" for a form whose page's
// referrer policy hides it (and from sandboxed frames and opaque origins):
// that counts only when Sec-Fetch-Site says the post came from this origin,
// which an opaque-origin frame never does. Sec-Fetch-Site, when sent, must
// not name another site.
func (p *Pages) sameOrigin(r *http.Request) bool {
	site := r.Header.Get("Sec-Fetch-Site")
	if site != "" && site != "same-origin" && site != "none" {
		return false
	}
	switch o := r.Header.Get("Origin"); o {
	case "":
		return true
	case "null":
		return site == "same-origin"
	default:
		return weborigin.Same(r, o, p.d.SecureCookies)
	}
}
