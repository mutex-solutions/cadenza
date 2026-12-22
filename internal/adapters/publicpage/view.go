package publicpage

import (
	"fmt"
	"html/template"
	"net/url"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// view is what page.html shows: a copy, or a message with an optional form.
type view struct {
	Title   string
	Style   template.CSS
	Copy    *sharing.Copy
	By      string
	Note    string
	Summary template.HTML
	Parts   []part
	// Post is the attachments for the viewer script; Base is the page's
	// path, under which it finds the copy's files.
	Post []library.AttachmentView
	Base string
	// Live is the copy's id on a page sent to a person (/s/): the page
	// script follows the reader's changes and drops the copy when it is
	// taken back. Empty on public pages, which have no reader to follow.
	Live    string
	Message string
	Form    *form
	Link    *link
	// Report links to the report form about this page; empty hides it.
	Report string
	// Remove links to the page that takes this public page down, for the
	// account it was published to and admins; empty hides it.
	Remove string
	// App is Open in Cadenza and Get the app, on a phone's browser only.
	App *appBar
}

type link struct {
	Href, Text string
}

// reportLink is the report form (in the web app, at /report on this server
// or redirected to it) with the page's full address filled in. Without a
// public URL the form opens empty, since it needs the whole address.
func reportLink(publicURL, path string) string {
	if publicURL == "" {
		return "/report"
	}
	return "/report?url=" + url.QueryEscape(strings.TrimRight(publicURL, "/")+path)
}

// form is a one-button form posting an invite's secret and its CSRF token.
// TurnstileKey, when set, adds Cloudflare Turnstile's check to it.
type form struct {
	Action, Token, CSRF, Button   string
	TurnstileKey, TurnstileAction string
}

// part is one attachment: an image, a file link, or a template's slots
// drawn without script.
type part struct {
	Name  string
	Href  string
	Image bool
	Slots template.HTML
}

// copyView lays out a copy from its readable content (sharing.Readable).
// The summary and every markdown field were rendered on this server. The
// parts are drawn here without script; Post is the same attachments as
// JSON for the app's viewer, which draws them as the app does.
func copyView(c *sharing.Copy, content sharing.CopyContent, base, note string) view {
	v := view{Copy: c, Note: note, By: byLine(c), Summary: template.HTML(content.Post.SummaryHTML), //nolint:gosec // rendered and sanitized here
		Base: base, Post: content.Post.Attachments}
	for _, a := range content.Post.Attachments {
		switch {
		case a.File != nil:
			v.Parts = append(v.Parts, part{Name: a.File.Name, Href: base + "/files/" + a.File.SHA256,
				Image: strings.HasPrefix(a.File.Type, "image/")})
		case len(a.Data) > 0:
			v.Parts = append(v.Parts, part{Name: a.Template, Slots: slotsHTML(a.Data, base)})
		}
	}
	return v
}

// requestView is a share request's page: who sent it and what kind of
// thing, never the title, and a link to answer it in the app.
func requestView(it sharing.SharedItem, appURL string) view {
	v := view{Title: "Waiting for you to accept", Message: fmt.Sprintf("%s wants to share %s with you. "+
		"Nothing shows until you accept it in Shared with you.", sender(it.From), article(it.Kind))}
	if appURL != "" {
		v.Link = &link{Href: strings.TrimRight(appURL, "/") + "/shared", Text: "Open Shared with you"}
	}
	return v
}

// sender names a person with their handle and server, as requests always do.
func sender(p sharing.Person) string {
	who := p.Name
	switch {
	case p.Handle == "" && who == "":
		return "Someone on " + p.Server
	case p.Handle == "":
		return who + " on " + p.Server
	case who == "":
		return "@" + p.Handle + " on " + p.Server
	}
	return who + " (@" + p.Handle + " on " + p.Server + ")"
}

// article is "a post", "an upload": the kind of thing, never its title.
func article(kind string) string {
	if kind == "" {
		return "something"
	}
	if strings.ContainsRune("aeiou", rune(kind[0])) {
		return "an " + kind
	}
	return "a " + kind
}

func byLine(c *sharing.Copy) string {
	by := c.Content.Author
	if c.SentBy != "" && c.SentBy != by {
		by += ", sent by " + c.SentBy
	}
	return by
}
