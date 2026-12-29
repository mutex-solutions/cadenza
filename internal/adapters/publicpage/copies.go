package publicpage

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func (p *Pages) public(w http.ResponseWriter, r *http.Request) {
	c, err := p.d.Sharing.PublicCopy(r.Context(), r.PathValue("slug"))
	if kernel.HasReason(err, kernel.ReasonOff) {
		p.switchedOff(w, r)
		return
	}
	if err != nil {
		// The server that sent the copy names its id here, which no visitor
		// knows: it alone learns that the page is hidden, not gone.
		if id := r.Header.Get("Cadenza-Copy"); id != "" && p.d.Sharing.HiddenPublic(r.Context(), r.PathValue("slug"), id) {
			w.Header().Set("Cadenza-Copy-State", "hidden")
		}
		p.fail(w, err)
		return
	}
	base := "/p/" + c.Slug
	kept, err := p.kept.page(c, base, func() view { return copyView(c, p.d.Sharing.Readable(c), base, "Public page · read-only") })
	if err != nil {
		p.fail(w, err)
		return
	}
	v := view{Title: c.Content.Title, Copy: c, Report: reportLink(p.d.PublicURL, base, c.Content.Version)}
	v.App = p.appBar(r)
	if p.mayRemove(r, c) {
		v.Remove, v.RemoveAs = base+"/remove", "Unpublish"
	}
	p.renderKept(w, v, kept)
}

// switchedOff is the page at an address that was switched off or ended. The
// account it belongs to, and an admin, can still remove it here. The server
// that sent the page reads from the header that it is not gone. The answer is
// 403 because servers from before v0.3.9 take a page that answers 404 as gone.
func (p *Pages) switchedOff(w http.ResponseWriter, r *http.Request) {
	v := view{Title: "This page is closed", Message: "Ask the person who gave you the link.", App: p.appBar(r)}
	if _, err := p.removable(r); err == nil {
		v.Remove, v.RemoveAs = "/p/"+r.PathValue("slug")+"/remove", removeClosed
	}
	w.Header().Set("Cadenza-Copy-State", "off")
	p.render(w, http.StatusForbidden, v)
}

// removeClosed names the removal of a page that nobody can open already:
// Unpublish is what closed it.
const removeClosed = "Remove this page"

// closed reports whether the page at the address is switched off or ended.
func (p *Pages) closed(r *http.Request) bool {
	_, err := p.d.Sharing.PublicCopy(r.Context(), r.PathValue("slug"))
	return kernel.HasReason(err, kernel.ReasonOff)
}

// removable is the page at the address if the signed-in viewer may take it down.
func (p *Pages) removable(r *http.Request) (*sharing.Copy, error) {
	viewer, err := p.viewer(r.Context(), r)
	if err != nil {
		return nil, kernel.NotFound("no such page")
	}
	return p.d.Sharing.RemovablePublic(r.Context(), viewer, r.PathValue("slug"))
}

// mayRemove reports whether the signed-in viewer may take the page down:
// the account it was published to, or an admin.
func (p *Pages) mayRemove(r *http.Request, c *sharing.Copy) bool {
	viewer, err := p.viewer(r.Context(), r)
	if err != nil {
		return false
	}
	ok, err := p.d.Sharing.MayRemovePublic(r.Context(), viewer, c)
	if err != nil {
		p.d.Log.ErrorContext(r.Context(), "public page", "error", err)
	}
	return ok
}

// removeForm asks before a public page is taken down. It is the one place
// a page can be removed when the source that sent it is no longer
// connected, so it is on the server that holds the page.
func (p *Pages) removeForm(w http.ResponseWriter, r *http.Request) {
	c, err := p.removable(r)
	if err != nil {
		p.fail(w, err)
		return
	}
	v := view{Title: "Unpublish this page?", Message: "The link to “" + c.Content.Title + "” stops working for everyone. " +
		"The original isn't changed.",
		Form: &form{Action: "/p/" + c.Slug + "/remove", Button: "Unpublish"}}
	if p.closed(r) {
		v.Title, v.Form.Button = removeClosed+"?", removeClosed
		v.Message = "“" + c.Content.Title + "” is closed already. Once removed, it can't be turned on again. The original isn't changed."
	}
	v.Form.CSRF = p.formToken(w, r)
	p.render(w, http.StatusOK, v)
}

func (p *Pages) remove(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxForm)
	button, done := "Unpublish", view{Title: "Page unpublished", Message: "Its link no longer works. The original isn't changed."}
	if p.closed(r) {
		button, done = removeClosed, view{Title: "Page removed", Message: "The original isn't changed."}
	}
	if !p.sameOrigin(r) || r.ParseForm() != nil || !p.validFormToken(r) {
		p.render(w, http.StatusForbidden, view{Title: "That didn't work", Message: "Open the page again and press " + button + "."})
		return
	}
	viewer, err := p.viewer(r.Context(), r)
	if err != nil {
		p.fail(w, kernel.NotFound("no such page"))
		return
	}
	if err := p.d.Sharing.RemovePublic(r.Context(), viewer, r.PathValue("slug")); err != nil {
		p.fail(w, err)
		return
	}
	p.render(w, http.StatusOK, done)
}

func (p *Pages) publicFile(w http.ResponseWriter, r *http.Request) {
	c, err := p.d.Sharing.PublicCopy(r.Context(), r.PathValue("slug"))
	p.file(w, r, c, err)
}

func (p *Pages) person(w http.ResponseWriter, r *http.Request) {
	viewer, err := p.viewer(r.Context(), r)
	if kernel.Is(err, kernel.KindUnauthorized) {
		p.signInFirst(w, r, r.PathValue("slug"))
		return
	}
	if err != nil {
		p.fail(w, err)
		return
	}
	slug := r.PathValue("slug")
	var after int64
	if p.d.LastChange != nil {
		after = p.d.LastChange() // before the copy is read, so nothing falls between
	}
	c, err := p.d.Sharing.PersonCopy(r.Context(), viewer, slug)
	if kernel.Is(err, kernel.KindNotFound) {
		p.request(w, r, viewer, slug)
		return
	}
	if err != nil {
		p.fail(w, err)
		return
	}
	v := copyView(c, p.d.Sharing.Readable(c), "/s/"+c.Slug, "Shared with you · read-only")
	from, err := p.d.Sharing.Sender(r.Context(), viewer, c)
	if err != nil {
		p.fail(w, err)
		return
	}
	v.By = sender(from)
	if c.Owner != viewer {
		v.Report = personReportLink(p.d.AppURL, c)
		v.Leave = personRemoveLink(p.d.AppURL, c)
		v.Library = strings.TrimRight(p.d.AppURL, "/") + "/"
	}
	v.Live, v.After = c.ID, after
	v.App = p.appBar(r)
	p.render(w, http.StatusOK, v)
}

// signInFirst is what every address under /s/ answers somebody signed out,
// also one that leads nowhere: a stranger must not learn which exist.
func (p *Pages) signInFirst(w http.ResponseWriter, r *http.Request, slug string) {
	back := url.QueryEscape("/s/" + slug)
	p.render(w, http.StatusUnauthorized, view{
		Title: "Sign in to continue", Message: "Use your account on this server.",
		Link: &link{Href: "/signin?return=" + back, Text: "Sign in", Button: true}, App: p.appBar(r),
	})
}

// request explains a copy that waits for the viewer to accept it: who sent
// it and what kind of thing, and where to answer. The page itself
// never accepts: the answer, with its Undo, is in the app.
func (p *Pages) request(w http.ResponseWriter, r *http.Request, viewer kernel.OwnerID, slug string) {
	it, err := p.d.Sharing.PersonRequest(r.Context(), viewer, slug)
	if kernel.Is(err, kernel.KindNotFound) {
		p.invitation(w, r, viewer, slug)
		return
	}
	if err != nil {
		p.fail(w, err)
		return
	}
	v := requestView(it, p.d.AppURL)
	v.App = p.appBar(r)
	p.render(w, http.StatusOK, v)
}

func (p *Pages) personFile(w http.ResponseWriter, r *http.Request) {
	c, err := p.personCopy(r)
	p.file(w, r, c, err)
}

// personCopy is the /s/ copy if the signed-in viewer may open it.
func (p *Pages) personCopy(r *http.Request) (*sharing.Copy, error) {
	viewer, err := p.viewer(r.Context(), r)
	if err != nil {
		return nil, err
	}
	return p.d.Sharing.PersonCopy(r.Context(), viewer, r.PathValue("slug"))
}

// viewer is the account signed in with the web session cookie.
func (p *Pages) viewer(ctx context.Context, r *http.Request) (kernel.OwnerID, error) {
	ck, err := r.Cookie(p.sessionCookieName())
	if err != nil || ck.Value == "" {
		return "", kernel.Unauthorized("not signed in")
	}
	pr, err := p.d.Access.Authenticate(ctx, ck.Value)
	if err != nil {
		return "", err
	}
	if !pr.Person() {
		return "", kernel.Unauthorized("not signed in")
	}
	return pr.Owner, nil
}

// file redirects to a short-lived signed link for one of the copy's files,
// and only to where this server's files are served from.
func (p *Pages) file(w http.ResponseWriter, r *http.Request, c *sharing.Copy, err error) {
	sha := r.PathValue("sha")
	if err == nil && !media.ValidSHA256(sha) {
		err = kernel.NotFound("no such file")
	}
	if err == nil {
		var u files.FileURL
		if u, err = p.d.Sharing.CopyFile(r.Context(), c, sha); err == nil {
			p.redirect(w, u.URL)
			return
		}
	}
	if kernel.Is(err, kernel.KindNotFound) || kernel.Is(err, kernel.KindUnauthorized) {
		http.NotFound(w, r)
		return
	}
	p.logger(w).Error("public page file", "error", err)
	http.Error(w, "something went wrong", http.StatusInternalServerError)
}
