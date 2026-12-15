// Package selfupdate replaces the running cadenza binary with a published
// release: it finds the release, downloads the archive for this OS and
// architecture, checks it against the release's checksums.txt, and swaps the
// binary in only after the new one has run. `cadenza upgrade` drives it.
package selfupdate

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// DefaultReleases is where releases are published (RELEASING.md).
const DefaultReleases = "https://github.com/mutex-solutions/cadenza/releases"

// maxDownload bounds an archive or checksum download; a release archive is
// about 15 MB.
const maxDownload = 200 << 20

// Source is a GitHub-style release page: BaseURL/latest redirects to
// BaseURL/tag/<tag>, and assets are at BaseURL/download/<tag>/<name>.
type Source struct {
	HTTP    *http.Client
	BaseURL string
}

// ErrNotFound means the release or the asset does not exist.
var ErrNotFound = errors.New("not found")

// ErrBadVersion means a version is not a strict release number, so it
// cannot be put into a download URL (spec.ValidVersion).
var ErrBadVersion = errors.New("not a release version such as 0.2.1")

// Latest returns the newest release's version, without the leading "v".
// It follows no redirect: the target of BaseURL/latest names the tag, and
// reading it needs no API call (and no API rate limit).
func (s Source) Latest(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.BaseURL+"/latest", nil)
	if err != nil {
		return "", err
	}
	c := *s.HTTP
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	loc := res.Header.Get("Location")
	_, tag, ok := strings.Cut(loc, "/tag/")
	if res.StatusCode/100 != 3 || !ok || tag == "" {
		return "", fmt.Errorf("the releases page answered %d without naming the latest release", res.StatusCode)
	}
	if !spec.ValidVersion(tag) {
		return "", fmt.Errorf("the latest release is named %q: %w", tag, ErrBadVersion)
	}
	return strings.TrimPrefix(tag, "v"), nil
}

// Download returns the asset name of release version.
func (s Source) Download(ctx context.Context, version, name string) ([]byte, error) {
	if !spec.ValidVersion(version) {
		return nil, fmt.Errorf("version %q: %w", version, ErrBadVersion)
	}
	u := s.BaseURL + "/download/v" + strings.TrimPrefix(version, "v") + "/" + name
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	c := *s.HTTP
	c.CheckRedirect = checkRedirect
	res, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("%s: %w", u, ErrNotFound)
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %d", u, res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxDownload+1))
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", u, err)
	}
	if len(b) > maxDownload {
		return nil, fmt.Errorf("%s is larger than %d MB", u, maxDownload>>20)
	}
	return b, nil
}

// redirectHosts are where GitHub sends release downloads.
var redirectHosts = map[string]bool{"github.com": true, "objects.githubusercontent.com": true, "release-assets.githubusercontent.com": true}

// maxRedirects bounds a download's redirects.
const maxRedirects = 5

// checkRedirect follows a download only over HTTPS to GitHub's own hosts.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("too many redirects downloading %s", via[0].URL)
	}
	if req.URL.Scheme != "https" || !redirectHosts[req.URL.Hostname()] {
		return fmt.Errorf("refused a redirect to %s://%s: downloads only come from GitHub over HTTPS", req.URL.Scheme, req.URL.Host)
	}
	return nil
}

// Checksums parses checksums.txt: one "<sha256 hex>  <file name>" per line.
func Checksums(b []byte) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 {
			out[strings.TrimPrefix(f[1], "*")] = strings.ToLower(f[0])
		}
	}
	return out
}
