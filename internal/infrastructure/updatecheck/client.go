package updatecheck

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

// endpoint is compiled into every build.
const endpoint = "https://updates.mutex.solutions/v1/cadenza/check"

// signingKey puts the key together that signs the request: HMAC-SHA256(the
// project's master key, the version), so each release has its own. A
// release's build sets it (maskkey/, release.yml), and checks the result. Nil:
// this build has no key and sends nothing.
var signingKey func() []byte

const (
	releaseURL = "https://github.com/mutex-solutions/cadenza/releases/tag/v"
	maxAnswer  = 4096
	timeout    = 10 * time.Second
)

var stable = regexp.MustCompile(`^(0|[1-9]\d{0,3})\.(0|[1-9]\d{0,3})\.(0|[1-9]\d{0,3})$`)

// Client sends the update check's request.
type Client struct {
	version, method, endpoint string
	// key is called for each signature, so the key itself is not kept.
	key func() []byte
}

// New is nil in a build without a key.
func New(version, method string) *Client {
	if signingKey == nil {
		return nil
	}
	return &Client{version: version, method: method, endpoint: endpoint, key: signingKey}
}

// httpClient uses the process's outbound proxy (HTTPS_PROXY, NO_PROXY) and
// follows no redirect, which would take the id to another host. It is not
// safedial's: the address is fixed, and a proxy is usually a private one.
var httpClient = func() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DisableCompression, t.DisableKeepAlives = true, true
	return &http.Client{Transport: t, Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}()

// Ask sends one request. The result is ok, unreachable, http_<status> or
// bad_answer; latest is "" when it is not known.
func (c *Client) Ask(ctx context.Context, id, mode string) (result, latest string) {
	ctx, end := tracework.Start(ctx, "server.update")
	defer end()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url(mode), nil)
	if err != nil {
		return "unreachable", ""
	}
	for _, h := range c.headers(id, time.Now(), nonce()) {
		req.Header.Set(h[0], h[1])
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return "unreachable", "" // the error stays out: it can name a proxy
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusNoContent: // no version is published yet
		return "ok", ""
	case http.StatusOK:
	default:
		return "http_" + strconv.Itoa(res.StatusCode), ""
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	if err != nil {
		return "unreachable", ""
	}
	if latest = parse(body); latest == "" {
		return "bad_answer", ""
	}
	return "ok", latest
}

// parse returns the version of an answer, "" for anything that is not a
// stable release of this project: the answer is text from outside.
func parse(body []byte) string {
	var a struct{ Version, URL string }
	if len(body) > maxAnswer || json.Unmarshal(body, &a) != nil || !stable.MatchString(a.Version) || a.URL != releaseURL+a.Version {
		return ""
	}
	return a.Version
}

// Request is the request Ask would send now, a line per part.
func (c *Client) Request(id, mode string) []string {
	out := []string{"GET " + c.url(mode)}
	for _, h := range c.headers(id, time.Now(), nonce()) {
		out = append(out, h[0]+": "+h[1])
	}
	return out
}

func (c *Client) url(mode string) string {
	return c.endpoint + "?" + url.Values{"method": {c.method}, "mode": {mode}}.Encode()
}

// headers is every header the request carries, in order (net/http adds Host,
// and Connection: close on HTTP/1.1). Ask and Request share it, so what is
// shown is what is sent.
func (c *Client) headers(id string, now time.Time, nonce string) [][2]string {
	at := strconv.FormatInt(now.Unix(), 10)
	token := "none: this build has no signing key and never sends the request"
	if c.key != nil {
		m := hmac.New(sha256.New, c.key())
		m.Write([]byte(id + ":" + at + ":" + nonce))
		token = hex.EncodeToString(m.Sum(nil))
	}
	return [][2]string{
		{"X-Client-Session", id},
		{"X-Client-Version", c.version},
		{"X-Request-Time", at},
		{"X-Request-Id", nonce},
		{"X-Request-Token", token},
		{"User-Agent", "Cadenza"},
		{"Accept", "application/json"},
	}
}

func nonce() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails (crypto/rand)
	return hex.EncodeToString(b)
}

// Describe writes what a build of this version would send, for
// `cadenza-server update-check`: no database, no network, and never the key.
// The release checks the signature of the example, whose id the update
// service refuses (scripts/update-check-key.py).
func Describe(w io.Writer, version string) {
	key := "present"
	if signingKey == nil {
		key = "absent"
	}
	c := &Client{version: version, method: "unknown", endpoint: endpoint, key: signingKey}
	lines := c.Request("00000000-0000-0000-0000-000000000000", "local")
	lines = slices.Concat([]string{"version: " + version, "signing key: " + key, "request: " + lines[0]}, lines[1:])
	for _, l := range lines {
		fmt.Fprintln(w, l)
	}
}
