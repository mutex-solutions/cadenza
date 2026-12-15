package links

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Link is a parsed canonical address: https://<host>/<a|p|s>/<id>.
type Link struct {
	Scheme string // https, or http for a server on a local network
	Host   string // lowercase, with the port when there is one
	Kind   string // spec.LinkArtifact, spec.LinkPublic or spec.LinkShared
	ID     string // artifact id or copy slug
}

// prefixes maps the first path segment to the link's kind. /t/ is the
// address before v0.2 and still means an artifact.
var prefixes = map[string]string{"a": spec.LinkArtifact, "t": spec.LinkArtifact, "p": spec.LinkPublic, "s": spec.LinkShared}

// paths maps a kind back to its canonical path segment.
var paths = map[string]string{spec.LinkArtifact: "a", spec.LinkPublic: "p", spec.LinkShared: "s"}

// idPattern is what ids and slugs look like.
var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// errNotALink is what anything else gets, in the mock's words.
func errNotALink() error {
	return kernel.Invalid("that isn't a Cadenza link").WithFix("paste a link like https://cadenza.example.com/a/<id>")
}

// Parse reads a pasted link. It accepts a missing scheme
// (cadenza.example.com/a/x), the old /t/ address, a trailing slash, a query
// or a fragment, and a cadenza://open?url=… link wrapping any of these.
func Parse(raw string) (Link, error) {
	raw = strings.TrimSpace(raw)
	if inner, ok := unwrapOpenIn(raw); ok {
		raw = inner
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return Link{}, errNotALink()
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	kind, ok := prefixes[parts[0]]
	if !ok || len(parts) != 2 || !idPattern.MatchString(parts[1]) {
		return Link{}, errNotALink()
	}
	return Link{Scheme: u.Scheme, Host: strings.ToLower(u.Host), Kind: kind, ID: parts[1]}, nil
}

// String is the link's canonical address.
func (l Link) String() string {
	return l.Scheme + "://" + l.Host + "/" + paths[l.Kind] + "/" + l.ID
}

// OpenInApp is the address of the Open in Cadenza button for a canonical
// link: cadenza://open?url=<link>. The app opens it like a pasted link.
func OpenInApp(link string) string {
	return "cadenza://open?url=" + url.QueryEscape(link)
}

// unwrapOpenIn returns the link inside a cadenza://open?url=… address.
func unwrapOpenIn(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "cadenza" || u.Host != "open" {
		return "", false
	}
	inner := u.Query().Get("url")
	return inner, inner != ""
}
