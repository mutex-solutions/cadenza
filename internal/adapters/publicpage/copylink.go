package publicpage

import (
	"fmt"
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// invitation is a copy's link for somebody signed in who hasn't accepted it:
// who sent it and what kind of thing it is, and the button that accepts it.
// Opening the link alone changes nothing.
func (p *Pages) invitation(w http.ResponseWriter, r *http.Request, viewer kernel.OwnerID, token string) {
	it, as, err := p.d.Sharing.CopyInvitation(r.Context(), viewer, token)
	if err != nil {
		p.notLetIn(w, r, err)
		return
	}
	seen := "they see your name"
	if as != "" {
		seen = "they will see you as @" + as
	}
	p.render(w, http.StatusOK, view{Title: "Accept this copy?", Message: fmt.Sprintf("%s shares %s with whoever has this link. "+
		"When you accept, it is in your Shared with you, and %s.", sender(it.From), article(it.Kind), seen),
		Form:   &form{Action: "/s/" + token + "/accept", CSRF: p.formToken(w, r), Button: "Accept", As: as},
		Report: reportLink(p.d.PublicURL, "/s/"+token, 0), App: p.appBar(r)})
}

// accept lets the signed-in viewer in at a copy's link and shows it at the
// address that stays theirs.
func (p *Pages) accept(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxForm)
	if !p.sameOrigin(r) || r.ParseForm() != nil || !p.validFormToken(r) {
		p.render(w, http.StatusForbidden, view{Title: "That didn't work", Message: "Open the link again and press Accept."})
		return
	}
	token := r.PathValue("slug")
	viewer, err := p.viewer(r.Context(), r)
	if kernel.Is(err, kernel.KindUnauthorized) {
		p.signInFirst(w, r, token)
		return
	}
	if err != nil {
		p.fail(w, err)
		return
	}
	if _, err := p.d.Sharing.AcceptCopyLink(r.Context(), viewer, token, r.PostForm.Get("as")); err != nil {
		p.notLetIn(w, r, err)
		return
	}
	c, err := p.d.Sharing.PersonCopy(r.Context(), viewer, token)
	if err != nil {
		p.fail(w, err)
		return
	}
	http.Redirect(w, r, "/s/"+c.Slug, http.StatusSeeOther) //nolint:gosec // the slug this server gave the copy
}

// notLetIn says why a link lets nobody new in.
func (p *Pages) notLetIn(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case kernel.HasReason(err, kernel.ReasonOff):
		p.render(w, http.StatusForbidden, view{Title: "This link is no longer active", Message: "Ask the person who gave it to you for a new one.", App: p.appBar(r)})
	case kernel.HasReason(err, kernel.ReasonUsed):
		p.render(w, http.StatusConflict, view{Title: "This link was already used", Message: "It was for one person, and somebody accepted it. " +
			"Ask the person who gave it to you for a new one.", App: p.appBar(r)})
	case kernel.HasReason(err, kernel.ReasonHandleChanged):
		p.render(w, http.StatusConflict, view{Title: "Your @name changed", Message: "Open the link again to see how they will see you.", App: p.appBar(r)})
	default:
		p.fail(w, err)
	}
}
