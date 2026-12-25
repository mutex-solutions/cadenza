package publicpage

import (
	"fmt"
	"html/template"
	"net/url"
	"regexp"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/media"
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
// JSON for the app's viewer, which draws them as the app does. A file the
// summary already shows is in neither.
func copyView(c *sharing.Copy, content sharing.CopyContent, base, note string) view {
	summary, placed := placeFiles(content.Post.SummaryHTML, content.Post.Attachments, base)
	v := view{Copy: c, Note: note, By: byLine(c.Content.Author, c.SentBy), Summary: template.HTML(summary), Base: base} //nolint:gosec // rendered and sanitized here
	for _, a := range content.Post.Attachments {
		if a.File != nil && placed[a.File.SHA256] {
			continue
		}
		v.Post = append(v.Post, a)
		switch {
		case a.File != nil:
			v.Parts = append(v.Parts, part{Name: a.File.Name, Href: base + "/files/" + a.File.SHA256,
				Image: isImage(*a.File)})
		case len(a.Data) > 0:
			v.Parts = append(v.Parts, part{Name: a.Template, Slots: slotsHTML(a.Data, base)})
		}
	}
	return v
}

// inlineFile is one of the copy's files as this server's renderer writes it.
var inlineFile = regexp.MustCompile(`<img src="` + library.FileScheme + `([^"]*)" alt="([^"]*)"[^>]*>`)

// placeFiles shows the summary's files from base/files/ and returns the hashes
// it placed. A file that is not attached to the copy is never linked.
func placeFiles(summary string, attachments []library.AttachmentView, base string) (string, map[string]bool) {
	attached := map[string]media.FileRef{}
	for _, a := range attachments {
		if a.File != nil {
			attached[a.File.SHA256] = *a.File
		}
	}
	placed := map[string]bool{}
	out := inlineFile.ReplaceAllStringFunc(summary, func(img string) string {
		m := inlineFile.FindStringSubmatch(img)
		sha, alt := m[1], m[2]
		f, ok := attached[sha]
		if !ok {
			return alt
		}
		placed[sha] = true
		href := base + "/files/" + url.PathEscape(sha)
		if isImage(f) {
			return fmt.Sprintf(`<img src="%s" alt="%s">`, esc(href), alt)
		}
		link := fmt.Sprintf(`<a href="%s" rel="noopener">%s</a>`, esc(href), esc(f.Name))
		if media.KindOf(f.Type) == media.KindVideo { // the link saves it
			return fmt.Sprintf(`<video src="%s" controls playsinline preload="metadata" aria-label="%s"></video> `, esc(href), esc(f.Name)) + link
		}
		return link
	})
	return out, placed
}

func isImage(f media.FileRef) bool { return strings.HasPrefix(f.Type, "image/") }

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

// byLine is a copy's author, and the agent that sent it when that is another.
func byLine(author, sentBy string) string {
	if sentBy != "" && sentBy != author {
		return author + ", sent by " + sentBy
	}
	return author
}
