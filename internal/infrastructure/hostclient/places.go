package hostclient

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

// linkPlaces is the contract's LinkPlaces.
type linkPlaces struct {
	Files []string `json:"files"`
	Pages []string `json:"pages"`
}

var (
	// pagePath is the path of a copy's page (sharing.copyPath).
	pagePath = regexp.MustCompile(`^/[ps]/[A-Za-z0-9_-]+$`)
	// confirmPath is where a source's owner confirms a connection.
	confirmPath = regexp.MustCompile(`(^|/)connect$`)
)

// webLink reads a link that can be a page of a source: a web address without
// a name or password in it, whose path is one of path.
func webLink(link string, path *regexp.Regexp) (*url.URL, bool) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || !path.MatchString(u.Path) {
		return nil, false
	}
	return u, true
}

// originOf is scheme://host[:port] as every client writes it: in lower case,
// without the port the scheme has anyway.
func originOf(u *url.URL) string {
	scheme, host := strings.ToLower(u.Scheme), strings.ToLower(u.Host)
	if port := map[string]string{"http": ":80", "https": ":443"}[scheme]; port != "" {
		host = strings.TrimSuffix(host, port)
	}
	return scheme + "://" + host
}

func isAt(u *url.URL, places []string) bool {
	return slices.ContainsFunc(places, func(p string) bool {
		at, err := url.Parse(p)
		return err == nil && originOf(at) == originOf(u)
	})
}

// isOf refuses u unless it is at the source whose API is at api, or at one of
// the places it names (Version.LinksAt). While the source doesn't say, the
// places it named last count and no others. A source from before servers named
// them can't tell: then u is let through.
func (c *Client) isOf(ctx context.Context, api string, u *url.URL, named func(linkPlaces) []string) error {
	api = strings.TrimRight(api, "/")
	if isAt(u, []string{api}) {
		return nil
	}
	last, known := c.places.last(api)
	if last != nil && isAt(u, named(*last)) {
		return nil
	}
	// Asked again before it is refused: the source may have moved them since.
	v, ok, err := c.version(ctx, api)
	switch {
	case err != nil || !ok:
		if known && last == nil {
			return nil
		}
		return errDoesNotSay()
	case v.LinksAt == nil && last != nil: // a server that can't tell now leaves them out
		return errDoesNotSay()
	}
	c.places.keep(api, v.LinksAt)
	if v.LinksAt == nil || isAt(u, named(*v.LinksAt)) {
		return nil
	}
	return errElsewhere
}

// errElsewhere says that a source named its places and an address is at none.
var errElsewhere = errors.New("not a place of the source")

func errDoesNotSay() error {
	return kernel.Unavailable("the source doesn't say where its links and files are right now").
		WithFix("try again in a moment")
}

func filesOf(p linkPlaces) []string { return p.Files }
func pagesOf(p linkPlaces) []string { return p.Pages }

// pageLink is link when it is the web address of a copy's page on the source
// at api, else "". The apps show a copy's link and agents are given it, so a
// host can't put anything else there. Its address may differ from the one
// that was called: a server's API can have one of its own.
// err is set only while the source doesn't say whether link is its page.
func (c *Client) pageLink(ctx context.Context, api, link string) (string, error) {
	u, ok := webLink(link, pagePath)
	if !ok {
		return "", nil
	}
	switch err := c.isOf(ctx, api, u, pagesOf); {
	case err == nil:
		return link, nil
	case errors.Is(err, errElsewhere):
		return "", nil
	default:
		return "", err
	}
}

// checkUploads refuses uploads to anywhere but the source at api and its file
// storage. It asks the source once, however many files there are.
func (c *Client) checkUploads(ctx context.Context, api string, uploads []files.Upload) error {
	seen := map[string]bool{}
	for _, up := range uploads {
		u, err := url.Parse(up.URL)
		if err != nil {
			return errNotItsStorage()
		}
		at := originOf(u)
		if seen[at] {
			continue
		}
		if len(seen) == maxUploadPlaces {
			return errNotItsStorage()
		}
		if err := c.isOf(ctx, api, u, filesOf); errors.Is(err, errElsewhere) {
			return errNotItsStorage()
		} else if err != nil {
			return err
		}
		seen[at] = true
	}
	return nil
}

// maxUploadPlaces is more than any server uses: its own disk or one storage.
const maxUploadPlaces = 3

func errNotItsStorage() error {
	return kernel.Unavailable("the source asked for files somewhere else than its own file storage")
}
