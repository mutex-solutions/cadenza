package publicpage

import (
	"net/http"
	"net/url"
	"strings"
)

// maxForm bounds the invite forms' bodies.
const maxForm = 4 << 10

func (p *Pages) stopForm(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	p.render(w, http.StatusOK, view{Title: "Stop all invites to this address", Message: "Nobody on this server will be able to " +
		"invite this email address again.", Form: &form{Action: "/invites/stop", Token: token, Button: "Stop all invites"}})
}

func (p *Pages) stop(w http.ResponseWriter, r *http.Request) {
	token, ok := p.token(w, r)
	if !ok {
		return
	}
	if err := p.d.Sharing.StopInvites(r.Context(), token); err != nil {
		p.fail(w, err)
		return
	}
	p.render(w, http.StatusOK, view{Title: "Invites stopped", Message: "This address won't get invites from this server again."})
}

func (p *Pages) inviteForm(w http.ResponseWriter, r *http.Request) {
	p.render(w, http.StatusOK, view{Title: "Someone shared something with you", Message: "Sign in to Cadenza on this server " +
		"(or sign up), then collect it here. It waits as a request: you choose whether to see it.",
		Form: &form{Action: "/invites/claim", Token: r.PathValue("token"), Button: "Collect it"}})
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
	if _, err := p.d.Sharing.ClaimInvite(r.Context(), viewer, token); err != nil {
		p.fail(w, err)
		return
	}
	w.Header().Set("Location", "/")
	w.WriteHeader(http.StatusSeeOther)
}

// token reads the invite secret from a form posted from this server's own
// page: a form posted from another site is refused, as the cookie would
// otherwise act for the reader.
func (p *Pages) token(w http.ResponseWriter, r *http.Request) (string, bool) {
	if !sameOrigin(r) {
		p.render(w, http.StatusForbidden, view{Title: "That didn't work", Message: "Open the link from the email again."})
		return "", false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxForm)
	if err := r.ParseForm(); err != nil {
		p.render(w, http.StatusBadRequest, view{Title: "That didn't work", Message: "Open the link from the email again."})
		return "", false
	}
	return strings.TrimSpace(r.PostForm.Get("token")), true
}

// sameOrigin reports whether a form post came from this host. Browsers send
// Origin on every POST; a request without one is not a browser's.
func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	return err == nil && u.Host == r.Host
}
