package publicpage

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// shareLink is the page at a link to an artifact: who shares what kind of
// thing, and Sign in or Accept. Opening it changes nothing, so a chat program
// that loads it for a preview takes nothing from anybody.
func (p *Pages) shareLink(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	viewer, err := p.viewer(r.Context(), r)
	if err != nil && !kernel.Is(err, kernel.KindUnauthorized) {
		p.fail(w, err)
		return
	}
	it, err := p.d.Sharing.LookShareLink(r.Context(), viewer, token)
	if err != nil {
		p.noWayIn(w, err)
		return
	}
	if it.State == sharingdomain.ShareAccepted {
		p.cameIn(w, it)
		return
	}
	who, meta := sharer(it.From)
	v := view{Title: who + " shares " + article(kindName(it.Kind)) + " with you", Meta: meta}
	if viewer == "" {
		v.Message = offer(it) + " Sign in to see it."
		v.Link = &link{Href: "/signin?return=" + url.QueryEscape("/l/"+token), Text: "Sign in or create an account", Button: true}
	} else {
		as, err := p.d.Sharing.SeenAs(r.Context(), viewer)
		if err != nil {
			p.fail(w, err)
			return
		}
		seen := "sees your name"
		if as != "" {
			seen = "will see you as @" + as
		}
		v.Message = offer(it) + " You will see everything in it, also older versions. Everybody who has it " + seen + "."
		v.Form = &form{Action: "/l/accept", Token: token, CSRF: p.formToken(w, r), Button: "Accept", As: as, Decline: strings.TrimRight(p.d.AppURL, "/") + "/"}
	}
	report, err := p.d.Sharing.ReportShareLink(r.Context(), token)
	if err != nil {
		p.noWayIn(w, err)
		return
	}
	v.Report = reportLink(p.d.PublicURL, report, 0)
	p.render(w, http.StatusOK, v)
}

// acceptShareLink lets the signed-in viewer in. The token is in the form, so
// the address of the call names no link.
func (p *Pages) acceptShareLink(w http.ResponseWriter, r *http.Request) {
	token, ok := p.token(w, r)
	if !ok {
		return
	}
	viewer, err := p.viewer(r.Context(), r)
	if kernel.Is(err, kernel.KindUnauthorized) {
		p.render(w, http.StatusUnauthorized, view{Title: "Sign in first", Message: "Sign in to Cadenza on this server, then open the link again."})
		return
	}
	if err != nil {
		p.fail(w, err)
		return
	}
	it, err := p.d.Sharing.AcceptShareLink(r.Context(), viewer, token, r.PostForm.Get("as"))
	if err != nil {
		p.noWayIn(w, err)
		return
	}
	p.cameIn(w, it)
}

// cameIn leads to the artifact. It is a page and no redirect: a form may not
// lead to another host, and the app can be on one.
func (p *Pages) cameIn(w http.ResponseWriter, it sharing.SharedItem) {
	p.render(w, http.StatusOK, view{Title: "It is in your library", Message: fmt.Sprintf("%s shares “%s” with you.", sender(it.From), it.Title),
		Link: &link{Href: strings.TrimRight(p.d.AppURL, "/") + "/a/" + url.PathEscape(it.ID), Text: "Open it", Button: true}})
}

// noWayIn says why a link lets this person not in.
func (p *Pages) noWayIn(w http.ResponseWriter, err error) {
	switch {
	case kernel.HasReason(err, kernel.ReasonOff):
		p.render(w, http.StatusForbidden, view{Title: "This link is no longer active", Message: "Ask the person who gave it to you for a new one."})
	case kernel.HasReason(err, kernel.ReasonUsed):
		p.render(w, http.StatusConflict, view{Title: "This link was already used", Message: "It was for one person, and somebody accepted it. " +
			"Ask the person who gave it to you for a new one."})
	case kernel.HasReason(err, kernel.ReasonOtherAddress):
		p.render(w, http.StatusForbidden, view{Title: "This was sent to another address", Message: "Sign in with the email address that got the " +
			"invitation, or ask who sent it for a new link."})
	case kernel.HasReason(err, kernel.ReasonHandleChanged):
		p.render(w, http.StatusConflict, view{Title: "Your @name changed", Message: "Open the link again to see how they will see you."})
	case kernel.HasReason(err, kernel.ReasonTooMany):
		p.render(w, http.StatusConflict, view{Title: "No more people can join", Message: "As many people as allowed have this already. " +
			"Ask the person who gave it to you to remove somebody first."})
	case kernel.Is(err, kernel.KindInvalid):
		p.render(w, http.StatusOK, view{Title: "This is your own link", Message: "It lets other people into your artifact. Give it to them."})
	default:
		p.fail(w, err)
	}
}

// sharer is the name of who shares, and in a smaller line whose name it is:
// anybody can choose a name, the handle and the server are this server's word.
func sharer(p sharing.Person) (name, meta string) {
	switch {
	case p.Handle == "":
		return orSomeone(p.Name), p.Server
	case p.Name == "":
		return "@" + p.Handle, p.Server
	}
	return p.Name, "@" + p.Handle + " on " + p.Server
}

func orSomeone(name string) string {
	if name == "" {
		return "Someone"
	}
	return name
}

// offer is what one may do with it.
func offer(it sharing.SharedItem) string {
	may := "view"
	if it.Role == librarydomain.RoleEdit {
		may = "edit"
	}
	return "You can " + may + " it."
}

// kindName is the kind of a thing in a title.
func kindName(kind string) string {
	switch kind {
	case "":
		return "artifact"
	case librarydomain.KindCanvas:
		return "note"
	}
	return kind
}
