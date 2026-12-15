// Package publicpage serves the pages people without the app read: a
// public copy at /p/<slug>, a copy sent to a person at /s/<slug> (signed in,
// R38), and the invite links (R40, R73). Pages work without JavaScript,
// carry a strict content policy with no scripts at all, and ask not to be
// indexed (threat model T9).
package publicpage

import (
	"context"
	"crypto/sha256"
	_ "embed" // the page template
	"encoding/base64"
	"html/template"
	"log/slog"
	"net/http"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/access"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/sharing"
)

//go:embed page.html
var pageHTML string

var page = template.Must(template.New("page").Parse(pageHTML))

// style is the pages' only CSS, allowed by its hash.
const style = `body{margin:0;font:1rem/1.55 system-ui,sans-serif;color:#1d1d1f;background:#fbfbf9}` +
	`main{max-width:46rem;margin:0 auto;padding:2rem 1.25rem 4rem}h1{font-size:1.6rem;line-height:1.25;margin:.25rem 0}` +
	`h2{font-size:1rem;margin:1.5rem 0 .25rem}.by,.meta{color:#6b6b70;font-size:.875rem;margin:0}` +
	`img{max-width:100%;height:auto;border:1px solid #e3e3e0;border-radius:.375rem}a{color:#2456c7}` +
	`pre,code{font:.875rem ui-monospace,monospace}button{font:inherit;padding:.5rem 1rem}` +
	`@media (prefers-color-scheme:dark){body{color:#ececec;background:#151516}.by,.meta{color:#a0a0a6}a{color:#7ea6ff}}`

// maxForm bounds the invite forms' bodies.
const maxForm = 4 << 10

// Deps are what the pages need.
type Deps struct {
	Sharing *sharing.Service
	Access  *access.Service
	Log     *slog.Logger
	// Storage is the object storage origins images load from, space-separated.
	Storage string
	// Cookie names the web session cookie.
	Cookie string
}

// Pages serves the public pages.
type Pages struct {
	d   Deps
	csp string
	mux *http.ServeMux
}

// New returns the pages' handler. Mount it at /p/, /s/ and /invites/.
func New(d Deps) *Pages {
	sum := sha256.Sum256([]byte(style))
	p := &Pages{d: d, mux: http.NewServeMux(),
		csp: "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'; img-src 'self'" + d.Storage +
			"; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"}
	p.mux.HandleFunc("GET /p/{slug}", p.public)
	p.mux.HandleFunc("GET /p/{slug}/files/{sha}", p.publicFile)
	p.mux.HandleFunc("GET /s/{slug}", p.person)
	p.mux.HandleFunc("GET /s/{slug}/files/{sha}", p.personFile)
	p.mux.HandleFunc("GET /invites/stop", p.stopForm)
	p.mux.HandleFunc("POST /invites/stop", p.stop)
	p.mux.HandleFunc("POST /invites/claim", p.claim)
	p.mux.HandleFunc("GET /invites/{token}", p.inviteForm)
	return p
}

func (p *Pages) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", p.csp)
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("Cache-Control", "no-store")
	p.mux.ServeHTTP(w, r)
}

func (p *Pages) public(w http.ResponseWriter, r *http.Request) {
	c, err := p.d.Sharing.PublicCopy(r.Context(), r.PathValue("slug"))
	if err != nil {
		p.fail(w, err)
		return
	}
	p.render(w, http.StatusOK, copyView(c, "/p/"+c.Slug, "Public copy · read-only"))
}

func (p *Pages) publicFile(w http.ResponseWriter, r *http.Request) {
	c, err := p.d.Sharing.PublicCopy(r.Context(), r.PathValue("slug"))
	p.file(w, r, c, err)
}

func (p *Pages) person(w http.ResponseWriter, r *http.Request) {
	c, err := p.personCopy(r)
	if kernel.Is(err, kernel.KindUnauthorized) {
		p.render(w, http.StatusUnauthorized, view{Title: "Sign in to see this", Message: "This was shared with one person. " +
			"Sign in to Cadenza on this server as them, then open the link again."})
		return
	}
	if err != nil {
		p.fail(w, err)
		return
	}
	p.render(w, http.StatusOK, copyView(c, "/s/"+c.Slug, "Shared with you · read-only"))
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
	ck, err := r.Cookie(p.d.Cookie)
	if err != nil || ck.Value == "" {
		return "", kernel.Unauthorized("not signed in")
	}
	pr, err := p.d.Access.Authenticate(ctx, ck.Value)
	if err != nil {
		return "", err
	}
	if pr.Role != access.RoleOwner {
		return "", kernel.Unauthorized("not signed in")
	}
	return pr.Owner, nil
}

// file redirects to a short-lived signed link for one of the copy's files.
func (p *Pages) file(w http.ResponseWriter, r *http.Request, c *sharing.Copy, err error) {
	if err == nil {
		var u string
		if u, err = p.fileURL(r.Context(), c, r.PathValue("sha")); err == nil {
			http.Redirect(w, r, u, http.StatusFound)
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

func (p *Pages) fileURL(ctx context.Context, c *sharing.Copy, sha string) (string, error) {
	u, err := p.d.Sharing.CopyFile(ctx, c, sha)
	return u.URL, err
}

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
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// token reads the invite secret from a posted form.
func (p *Pages) token(w http.ResponseWriter, r *http.Request) (string, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxForm)
	if err := r.ParseForm(); err != nil {
		p.render(w, http.StatusBadRequest, view{Title: "That didn't work", Message: "Open the link from the email again."})
		return "", false
	}
	return strings.TrimSpace(r.PostForm.Get("token")), true
}

// fail shows a missing page for anything not found, and logs the rest.
func (p *Pages) fail(w http.ResponseWriter, err error) {
	if kernel.Is(err, kernel.KindNotFound) {
		p.render(w, http.StatusNotFound, view{Title: "Nothing here", Message: "This link doesn't work. It may have been removed."})
		return
	}
	p.d.Log.Error("public page", "error", err)
	p.render(w, http.StatusInternalServerError, view{Title: "Something went wrong", Message: "Try again in a minute."})
}

func (p *Pages) render(w http.ResponseWriter, status int, v view) {
	v.Style = template.CSS(style) //nolint:gosec // a constant, allowed by its hash in the policy
	if v.Title == "" && v.Copy != nil {
		v.Title = v.Copy.Content.Title
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := page.Execute(w, v); err != nil {
		p.d.Log.Debug("writing a public page", "error", err)
	}
}
