package publicpage

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/url"
	"regexp"
	"sort"
	"strings"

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
	Message string
	Form    *form
	Link    *link
	// Report links to the report form about this page; empty hides it.
	Report string
}

// link is a plain link under the message.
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

// part is one attachment: an image, a file link, or a template's text.
type part struct {
	Name  string
	Href  string
	Image bool
	Lines []string
}

// copyView lays out a copy. The summary was rendered from Markdown on this
// server (sharing renders it on arrival); template data from wherever it
// came is shown only as plain text.
func copyView(c *sharing.Copy, base, note string) view {
	v := view{Copy: c, Note: note, By: byLine(c), Summary: template.HTML(c.Content.Post.SummaryHTML)} //nolint:gosec // rendered and sanitized here
	for _, a := range c.Content.Post.Attachments {
		switch {
		case a.File != nil:
			v.Parts = append(v.Parts, part{Name: a.File.Name, Href: base + "/files/" + a.File.SHA256,
				Image: strings.HasPrefix(a.File.Type, "image/")})
		case len(a.Data) > 0:
			v.Parts = append(v.Parts, part{Name: a.Template, Lines: textLines(a.Data)})
		}
	}
	return v
}

// requestView is a share request's page: who sent it and what kind of
// thing, never the title (R60), and a link to answer it in the app.
func requestView(it sharing.SharedItem, appURL string) view {
	v := view{Title: "Waiting for you to accept", Message: fmt.Sprintf("%s wants to share %s with you. "+
		"Nothing shows until you accept it in Shared with you.", sender(it.From), article(it.Kind))}
	if appURL != "" {
		v.Link = &link{Href: strings.TrimRight(appURL, "/") + "/shared", Text: "Open Shared with you"}
	}
	return v
}

// sender names a person with their handle and server, as requests always
// do (R74).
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

// tags matches HTML tags, which template data rendered elsewhere may hold.
var tags = regexp.MustCompile(`<[^>]*>`)

// maxLines bounds how much template text one part shows.
const maxLines = 200

// textLines flattens template data to "name: text" lines, tags removed.
func textLines(raw json.RawMessage) []string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	var out []string
	walk("", v, &out)
	return out
}

func walk(name string, v any, out *[]string) {
	if len(*out) >= maxLines {
		return
	}
	switch x := v.(type) {
	case string:
		text := strings.TrimSpace(tags.ReplaceAllString(x, " "))
		if text != "" && name != "sha256" && name != "preview_sha256" {
			*out = append(*out, label(name)+text)
		}
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			walk(k, x[k], out)
		}
	case []any:
		for _, e := range x {
			walk(name, e, out)
		}
	}
}

func label(name string) string {
	if name == "" {
		return ""
	}
	return strings.ReplaceAll(name, "_", " ") + ": "
}
