package publicpage

import (
	"context"
	"net/http"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func (p *Pages) public(w http.ResponseWriter, r *http.Request) {
	c, err := p.d.Sharing.PublicCopy(r.Context(), r.PathValue("slug"))
	if err != nil {
		p.fail(w, err)
		return
	}
	v := copyView(c, p.d.Sharing.Readable(c), "/p/"+c.Slug, "Public copy · read-only")
	v.Report = reportLink(p.d.PublicURL, "/p/"+c.Slug)
	v.App = p.appBar(r)
	p.render(w, http.StatusOK, v)
}

func (p *Pages) publicFile(w http.ResponseWriter, r *http.Request) {
	c, err := p.d.Sharing.PublicCopy(r.Context(), r.PathValue("slug"))
	p.file(w, r, c, err)
}

func (p *Pages) person(w http.ResponseWriter, r *http.Request) {
	viewer, err := p.viewer(r.Context(), r)
	if kernel.Is(err, kernel.KindUnauthorized) {
		if err := p.d.Sharing.CheckPersonLink(r.Context(), r.PathValue("slug")); err != nil {
			p.fail(w, err)
			return
		}
		p.render(w, http.StatusUnauthorized, view{Title: "Sign in to see this", Message: "This was shared with one person. " +
			"Sign in to Cadenza on this server as them, then open the link again.", App: p.appBar(r)})
		return
	}
	if err != nil {
		p.fail(w, err)
		return
	}
	slug := r.PathValue("slug")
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
	v.Live = c.ID
	v.App = p.appBar(r)
	p.render(w, http.StatusOK, v)
}

// request explains a copy that waits for the viewer to accept it: who sent
// it and what kind of thing, and where to answer. The page itself
// never accepts: the answer, with its Undo, is in the app.
func (p *Pages) request(w http.ResponseWriter, r *http.Request, viewer kernel.OwnerID, slug string) {
	it, err := p.d.Sharing.PersonRequest(r.Context(), viewer, slug)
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
	p.d.Log.Error("public page file", "error", err)
	http.Error(w, "something went wrong", http.StatusInternalServerError)
}
