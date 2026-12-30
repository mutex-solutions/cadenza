package webapp

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/pkg/httpencoding"
)

// Keys for agents are typed on a page of their own: the app's page with the
// hash of each of its scripts and styles in it (client/apps/web/scripts/keys-page.mjs),
// sent with a stricter policy than the app's. The app enters and leaves these
// addresses by loading them, so nothing another screen loaded lives on there.
//
// It is built into every web app and served also where the server has keys for
// agents switched off. One build serves every server, also as static files and
// from cadenza-web, which don't know the setting: the app asks the server, and
// says there that nothing is at this address. The cost is one more file in the
// build, held in memory as it is and compressed (43 KB and 24 KB). The policy is
// the same either way.
const (
	keysPageFile = "keys-page.html"
	keysHome     = "/settings/agent-keys"
)

type keysPage struct {
	body, gz []byte
	policy   string
}

var (
	hashList   = regexp.MustCompile(`(?s)<script type="importmap">(.*?)</script>`)
	configHash = regexp.MustCompile(`(<script src="/config\.js" integrity=")[^"]*"`)
)

// newKeysPage makes the page of a build, nil when the build has none. catalog
// is the build's, nil for one that isn't pruned. With api, the API's origin,
// config.js is the one that names it, not the build's.
func newKeysPage(files fs.FS, catalog map[string]*entry, api string) (*keysPage, error) {
	if catalog != nil && catalog[keysPageFile] == nil {
		return nil, nil //nolint:nilnil // a build without the page is no error
	}
	body, err := fs.ReadFile(files, keysPageFile)
	if catalog == nil && errors.Is(err, fs.ErrNotExist) {
		return nil, nil //nolint:nilnil // see above
	}
	if err != nil {
		return nil, err
	}
	list := hashList.FindSubmatch(body)
	if list == nil || !configHash.Match(body) {
		return nil, errors.New(keysPageFile + " has no hashes")
	}
	if api != "" {
		body = configHash.ReplaceAll(body, []byte("${1}"+hashOf(configJS(api))+`"`))
	}
	k := &keysPage{body: body, policy: keysPolicy(hashOf(list[1]), api)}
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	if _, err := zw.Write(body); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	k.gz = gz.Bytes()
	return k, nil
}

func hashOf(b []byte) string {
	h := sha256.Sum256(b)
	return "sha256-" + base64.StdEncoding.EncodeToString(h[:])
}

// keysPolicy lets the page run this server's own scripts and the list of
// their hashes, call this server and its API, and nothing else: no script or
// style in the page, no other origin, no frame around it or in it, no form
// that is sent, and no text that is made into markup or script.
func keysPolicy(list, api string) string {
	if api != "" {
		api = " " + api
	}
	return "default-src 'none'; script-src 'self' '" + list + "'; style-src 'self'; img-src 'self' data:; font-src 'self' data:; " +
		"connect-src 'self'" + api + "; manifest-src 'self'; frame-src 'none'; worker-src 'none'; object-src 'none'; base-uri 'none'; " +
		"form-action 'none'; frame-ancestors 'none'; require-trusted-types-for 'script'; trusted-types 'none'"
}

// has says whether the page is the one for an address; a build without the page has none.
func (k *keysPage) has(p string) bool {
	p = path.Clean(p)
	return k != nil && (p == keysHome || strings.HasPrefix(p, keysHome+"/"))
}

// setHeaders replaces the app's policy, and lets nothing keep the page: each
// visit has the page and the hashes of the version that runs.
func (k *keysPage) setHeaders(h http.Header) {
	h.Set("Content-Security-Policy", k.policy)
	// Not Integrity-Policy: Safari then refuses every imported script, also one
	// whose hash is in the page's list. The build sees to it that each has one.
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cache-Control", "no-store")
}

func (k *keysPage) serve(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	k.setHeaders(h)
	h.Add("Vary", "Accept-Encoding")
	h.Set("Content-Type", "text/html; charset=utf-8")
	body := k.body
	if httpencoding.Accepts(r.Header.Get("Accept-Encoding"), gzipCopy.name) {
		h.Set("Content-Encoding", gzipCopy.name)
		body = k.gz
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		io.Copy(w, bytes.NewReader(body)) //nolint:errcheck // nothing left to report to a client that hung up
	}
}
