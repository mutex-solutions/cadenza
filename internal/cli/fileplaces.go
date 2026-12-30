// Where files may be sent to and read from: the server this CLI is paired
// with, and the places that server names (spec.Version.LinksAt).

package cli

import (
	"context"
	"net/netip"
	"net/url"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// sameOrigin reports whether both addresses have one scheme, host and port.
func sameOrigin(a, b *url.URL) bool {
	return a.Scheme == b.Scheme && strings.EqualFold(a.Hostname(), b.Hostname()) && usualPort(a) == usualPort(b)
}

// isAt reports whether u is at one of places.
func isAt(u *url.URL, places ...string) bool {
	return slices.ContainsFunc(places, func(p string) bool {
		at, err := url.Parse(p)
		return err == nil && at.Host != "" && sameOrigin(at, u)
	})
}

func linkLocalFile(u *url.URL) bool {
	ip, err := netip.ParseAddr(u.Hostname())
	return err == nil && ip.Unmap().IsLinkLocalUnicast()
}

// checkFileLink refuses a link to a file that is neither at the paired server
// nor at a place it names for files. While it names none, those it named last
// count and no others. A server from before they named places is taken at its
// word. One that doesn't say is KindUnavailable, whatever stands
// in the way, so that an answer with a file is not picked up without it.
func (c *client) checkFileLink(ctx context.Context, link string) error {
	u, err := url.Parse(link)
	if err != nil || u.Host == "" {
		return kernel.Invalid("the server at %s gave a link to a file that is not a web address", c.server).
			WithFix("ask the server's admin to check its file storage address")
	}
	if linkLocalFile(u) {
		return kernel.Invalid("the server gave a file link to a link-local address").
			WithFix("ask the server's admin to use a different file storage address")
	}
	if isAt(u, c.server) {
		return nil
	}
	last := c.lastPlaces()
	if namesFilesAt(last, u) || last == nil && c.capabilities != nil {
		return nil
	}
	// Asked again before it is refused: a command may wait for days, and the
	// server may keep its files somewhere else since.
	before := c.capabilities
	c.capabilities = nil
	now, err := c.version(ctx)
	if err != nil {
		c.capabilities = before
	}
	switch {
	case err != nil && !kernel.Is(err, kernel.KindNotFound), err == nil && now.LinksAt == nil && last != nil:
		return &kernel.Error{Kind: kernel.KindUnavailable, Err: err, Msg: "the server at " + c.server + " doesn't say where its files are",
			Fix: "run the same command again in a moment; if it stays so, ask the server's admin whether something blocks /api/v1/version"}
	case namesFilesAt(now.LinksAt, u), last == nil && now.LinksAt == nil:
		return nil
	}
	return kernel.Invalid("refused a link to a file at %s://%s: the server at %s doesn't name it as a place for its files", u.Scheme, u.Host, c.server).
		WithFix("ask the server's admin to check its file storage address, then run the same command again")
}

// namesFilesAt reports whether at names the place of u for files.
func namesFilesAt(at *spec.LinkPlaces, u *url.URL) bool {
	return at != nil && isAt(u, at.Files...)
}

// lastPlaces are the places the server named last, nil when it never did.
func (c *client) lastPlaces() *spec.LinkPlaces {
	last, _ := c.a.places.Load(c.server)
	at, _ := last.(*spec.LinkPlaces)
	return at
}
