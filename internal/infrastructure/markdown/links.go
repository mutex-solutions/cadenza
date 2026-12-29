package markdown

import (
	"net/url"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// External links open in a new tab and pass no referrer or ranking.
const (
	externalRel    = "noopener noreferrer nofollow"
	externalTarget = "_blank"
)

// An address and its title can stand once in a text and be used by name many
// times. All uses together write at most maxTargetsPerByte times the text's
// length, or minTargets in a short one; links past that keep only their words.
const (
	maxTargetsPerByte = 8
	minTargets        = 16 << 10
)

// linkPolicy removes links and images whose target is not allowed and marks
// external links. A removed link keeps its text; a removed image becomes its
// alt text.
type linkPolicy struct{}

func (linkPolicy) Transform(doc *ast.Document, reader text.Reader, pc parser.Context) {
	src := reader.Source()
	files, _ := pc.Get(filesKey).(map[string]string)
	var links []ast.Node
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n.(type) {
		case *ast.Link, *ast.AutoLink, *ast.Image:
			links = append(links, n)
		}
		return ast.WalkContinue, nil
	})
	room := min(maxAddresses, max(minTargets, maxTargetsPerByte*len(src)))
	for _, n := range links {
		switch n := n.(type) {
		case *ast.Link:
			if !fits(&room, n.Destination, n.Title) {
				unwrap(n)
				continue
			}
			apply(n, string(n.Destination), func() { unwrap(n) })
		case *ast.Image:
			if !fits(&room, n.Destination, n.Title) {
				replace(n, ast.NewString(textOf(n, src)))
				continue
			}
			if sha, ok := attached(files, string(n.Destination)); ok {
				n.Destination = []byte(library.FileScheme + sha)
				continue
			}
			// An image opens nothing, so one beside the post may stay.
			if safe, _ := classify(string(n.Destination)); !safe && !beside(string(n.Destination)) {
				replace(n, ast.NewString(textOf(n, src)))
			}
		case *ast.AutoLink:
			if n.AutoLinkType == ast.AutoLinkEmail {
				continue // drawn as mailto:
			}
			apply(n, string(n.URL(src)), func() { replace(n, ast.NewString(n.Label(src))) })
		}
	}
}

// maxAddresses is the most bytes the addresses and titles of a text's links
// and images add up to. Those written at the link are always within it: a text
// has at most MaxInput characters of four bytes. A reference repeats its own at
// every use, and past this a use is only its words.
const maxAddresses = 4*MaxInput + 100_000

// fits takes a link's address and title from room, if they fit.
func fits(room *int, address, title []byte) bool {
	n := len(address) + len(title)
	if n > *room {
		return false
	}
	*room -= n
	return true
}

// attached finds an image destination among the post's files by name:
// "shot.png", "./shot.png" or "shot%20one.png".
func attached(files map[string]string, dest string) (string, bool) {
	if len(files) == 0 {
		return "", false
	}
	name := strings.TrimPrefix(strings.TrimSpace(dest), "./")
	if u, err := url.PathUnescape(name); err == nil {
		name = u
	}
	if sha, ok := files[name]; ok {
		return sha, true
	}
	// A copied file may now have a one-line name. Keep the original Markdown.
	sha, ok := files[media.StoredName(name)]
	return sha, ok
}

// apply removes n if dest is unsafe, or marks it external.
func apply(n ast.Node, dest string, remove func()) {
	safe, external := classify(dest)
	switch {
	case !safe:
		remove()
	case external:
		n.SetAttributeString("rel", []byte(externalRel))
		n.SetAttributeString("target", []byte(externalTarget))
	}
}

// classify reports whether dest is an allowed link target and whether it
// leaves the site. Allowed: http, https, mailto, //host (external) and
// #anchors. A path or query without a host is a link into the app: not allowed.
func classify(dest string) (safe, external bool) {
	if strings.ContainsFunc(dest, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return false, false
	}
	u, err := url.Parse(strings.TrimSpace(dest))
	if err != nil {
		return false, false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return true, true
	case "mailto":
		return true, false
	case "":
		// No address of its own: only a place in the same post. A path would
		// open a screen of the app under words the reader trusts as the app's.
		return u.Host != "" || strings.HasPrefix(strings.TrimSpace(dest), "#"), u.Host != ""
	default:
		return false, false
	}
}

// beside reports whether dest is a path without scheme or host.
func beside(dest string) bool {
	if strings.ContainsFunc(dest, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return false
	}
	u, err := url.Parse(strings.TrimSpace(dest))
	return err == nil && u.Scheme == "" && u.Host == ""
}

func unwrap(n ast.Node) {
	parent := n.Parent()
	for c := n.FirstChild(); c != nil; {
		next := c.NextSibling()
		parent.InsertBefore(parent, n, c)
		c = next
	}
	parent.RemoveChild(parent, n)
}

func replace(n, r ast.Node) {
	n.Parent().ReplaceChild(n.Parent(), n, r)
}

// textOf is the plain text inside n, e.g. an image's alt text.
func textOf(n ast.Node, src []byte) []byte {
	var b []byte
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch c := c.(type) {
		case *ast.Text:
			b = append(b, c.Segment.Value(src)...)
		case *ast.String:
			b = append(b, c.Value...)
		}
		return ast.WalkContinue, nil
	})
	return b
}
