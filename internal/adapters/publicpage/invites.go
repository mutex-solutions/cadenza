package publicpage

import (
	"net/http"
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

func (p *Pages) inviteForm(w http.ResponseWriter, r *http.Request) {
	p.render(w, http.StatusOK, view{Title: "Someone shared something with you", Message: "Sign in to Cadenza on this server " +
		"(or sign up), then collect it here. It waits as a request: you choose whether to see it.",
		Form: &form{Action: "/invites/claim", Token: r.PathValue("token"), CSRF: p.formToken(w, r), Button: "Collect it"}})
}

func (p *Pages) claim(w http.ResponseWriter, r *http.Request) {
	token, ok := p.token(w, r)
	if !ok {
		return
	}
	viewer, err := p.viewer(r.Context(), r)
	if err != nil {
		p.render(w, http.StatusUnauthorized, view{Title: "Sign in first", Message: "Sign in to Cadenza on this server, then open the invite link again."})
		return
	}
	_, err = p.d.Sharing.ClaimInvite(r.Context(), viewer, token)
	switch {
	case kernel.HasReason(err, kernel.ReasonOtherAddress):
		p.render(w, http.StatusForbidden, view{Title: "This was sent to another address", Message: "Sign in to the account with the address " +
			"the email came to, then open the invite link again. A new address there has to be confirmed first. " +
			"Or ask the sender to send it to the address you use here."})
		return
	case err != nil:
		p.fail(w, err)
		return
	}
	// Not the library: a page is listed under Shared with you only.
	w.Header().Set("Location", "/shared")
	w.WriteHeader(http.StatusSeeOther)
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
