package e2e

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit/relaytest"
)

// companySignIn is a sign-in provider in-process. While refuses is set it
// answers a code with words of its own.
type companySignIn struct {
	*httptest.Server
	t       *testing.T
	key     *rsa.PrivateKey
	nonce   atomic.Value
	refuses atomic.Bool
}

func openCompanySignIn(t *testing.T) *companySignIn {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &companySignIn{t: t, key: key}
	p.Server = httptest.NewServer(http.HandlerFunc(p.answer))
	t.Cleanup(p.Close)
	return p
}

func (p *companySignIn) answer(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var out any
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		out = obj{"issuer": p.URL, "authorization_endpoint": p.URL + "/auth", "token_endpoint": p.URL + "/token",
			"jwks_uri": p.URL + "/jwks", "id_token_signing_alg_values_supported": []string{"RS256"}}
	case "/jwks":
		out = jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &p.key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"}}}
	case "/token":
		if p.refuses.Load() {
			w.WriteHeader(http.StatusBadRequest)
			out = obj{"error": "invalid_grant", "error_description": "made-up words of the provider"}
			break
		}
		out = obj{"access_token": "made-up-access", "token_type": "Bearer", "expires_in": 300, "id_token": p.idToken()}
	}
	_ = json.NewEncoder(w).Encode(out)
}

func (p *companySignIn) idToken() string {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: p.key}, (&jose.SignerOptions{}).WithHeader(jose.HeaderKey("kid"), "k1"))
	if err != nil {
		p.t.Error(err)
		return ""
	}
	now := time.Now()
	body, _ := json.Marshal(obj{"iss": p.URL, "sub": "made-up-subject", "aud": "cadenza", "nonce": p.nonce.Load(), "iat": now.Unix(),
		"exp": now.Add(5 * time.Minute).Unix(), "email": "sso@made-up.example.com", "email_verified": true, "name": "made-up colleague"})
	signed, err := signer.Sign(body)
	if err != nil {
		p.t.Error(err)
		return ""
	}
	token, _ := signed.CompactSerialize()
	return token
}

// signsIn goes the way of a browser and returns where it ends, and the id of
// the last request. more is what the provider adds to the address it sends the
// browser back with.
func (p *companySignIn) signsIn(s *system, more url.Values) (to, request string) {
	s.t.Helper()
	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := browser.Post(s.url+"/api/v1/auth/sso/start", "application/json", strings.NewReader("{}"))
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	var start spec.SSOStartOutput
	if raw, _ := io.ReadAll(res.Body); res.StatusCode != http.StatusOK || json.Unmarshal(raw, &start) != nil {
		s.t.Fatalf("company sign-in: %d %s", res.StatusCode, raw)
	}
	at, err := url.Parse(start.URL)
	if err != nil {
		s.t.Fatal(err)
	}
	p.nonce.Store(at.Query().Get("nonce"))
	back := url.Values{"state": {at.Query().Get("state")}, "code": {"made-up-code"}}
	for k, v := range more {
		back[k] = v
	}
	res, err = browser.Get(s.url + "/auth/sso/callback?" + back.Encode())
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	return res.Header.Get("Location"), res.Header.Get(spec.HeaderRequestID)
}

// put uploads data as the owner of s and returns the answer's status, the id
// of the request and the address it went to.
func (s *system) put(name string, data []byte) (status int, request, address string) {
	s.t.Helper()
	sum := sha256.Sum256(data)
	ref := media.FileRef{SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data)), Type: media.TypeHTML, Name: name}
	var up spec.UploadResponse
	s.api("POST", "/api/v1/uploads", spec.UploadRequest{Files: []media.FileRef{ref}}, &up)
	req, _ := http.NewRequest(up.Uploads[0].Method, up.Uploads[0].URL, bytes.NewReader(data))
	for k, v := range up.Uploads[0].Headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	return res.StatusCode, res.Header.Get(spec.HeaderRequestID), up.Uploads[0].URL
}

// reports sends the report form and returns the report's id and the request's.
func (s *system) reports(form obj) (report, request string) {
	s.t.Helper()
	body, _ := json.Marshal(form)
	res, err := http.Post(s.url+"/api/v1/reports", "application/json", bytes.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	out := obj{}
	if raw, _ := io.ReadAll(res.Body); res.StatusCode >= 300 || json.Unmarshal(raw, &out) != nil {
		s.t.Fatalf("report: %d %s", res.StatusCode, raw)
	}
	return str(out, "id"), res.Header.Get(spec.HeaderRequestID)
}

// logLine is the one line of log with words; when there is another number of them, the test fails.
func logLine(t *testing.T, log, words string) string {
	t.Helper()
	var found []string
	for line := range strings.Lines(log) {
		if strings.Contains(line, words) {
			found = append(found, line)
		}
	}
	if len(found) != 1 {
		t.Errorf("the log has %q %d times, want once:\n%s", words, len(found), log)
	}
	return strings.Join(found, "")
}

// People do what the app is for, with values that are marked, and things fail
// on the way. The whole log, at its most talkative, has none of the values:
// no address, name, title, file name, link, token or code, and nothing another
// server said. A line about a request has the request's id.
func TestTheLogHasNoneOfPeoplesWords(t *testing.T) {
	dbs := map[string]string{"sqlite": ""}
	if url := os.Getenv(postgresEnv); url != "" {
		dbs["postgres"] = url
	}
	for name, url := range dbs {
		t.Run(name, func(t *testing.T) { walkWithMarks(t, url) })
	}
}

// walk is a server people use with marked values, and its whole log.
type walk struct {
	*town
	ana, bao *person
	company  *companySignIn
	relay    *relaytest.Relay
	away     atomic.Bool // the relay refuses, with words of its own
	relayURL string
	log      lockedBuffer
	marks    []string
}

func walkWithMarks(t *testing.T, database string) {
	w := &walk{town: &town{t: t, mail: openMailbox(t)}, company: openCompanySignIn(t), relay: relaytest.New(bytes.Repeat([]byte("k"), 32), time.Now)}
	rs := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if w.away.Load() {
			http.Error(rw, "made-up words of the relay", http.StatusBadRequest)
			return
		}
		w.relay.ServeHTTP(rw, r)
	}))
	t.Cleanup(rs.Close)
	w.relayURL = rs.URL
	w.base = startLogged(t, database, map[string]string{
		"CADENZA_SMTP_URL": "smtp://" + w.mail.addr, "CADENZA_SMTP_FROM": "Cadenza <cadenza@example.com>",
		"CADENZA_SIGNUP": "open", "CADENZA_SHARE_HOSTS_LOOPBACK": "1", "CADENZA_PUSH_RELAY": rs.URL,
		"CADENZA_SSO_ALLOW_HTTP": "1", "CADENZA_SSO_ALLOW_LOOPBACK": "1",
		ownAddr: "127.0.0.1:0", "CADENZA_DISCOVERY": "off", "CADENZA_UPDATE_CHECK": "off",
	}, &w.log)
	w.base.must(w.base.owner, "POST", "/api/v1/server/mode", obj{"mode": "public"})
	w.ana = w.settle(w.base.owner, "madeupana", "made-up Ana")
	w.bao = w.settle(w.signIn("bao@made-up.example.com"), "madeupbao", "made-up Bao")
	w.marks = []string{"made-up", "madeup", "made+up", "made%20up", w.ana.owner, w.bao.owner}

	w.invites()
	w.notifies()
	w.reportsAPage(w.shares())
	w.companySignsIn()
	w.failsToStore()

	for _, mark := range w.marks {
		if mark == "" {
			t.Fatal("a value to look for is empty")
		}
		for line := range strings.Lines(w.log.String()) {
			if strings.Contains(strings.ToLower(line), strings.ToLower(mark)) {
				t.Errorf("%q is in the log: %s", mark, line)
			}
		}
	}
}

// tail is the secret part of a link.
func tail(link string) string { return link[strings.LastIndex(link, "/")+1:] }

func (w *walk) invites() {
	w.ana.ok("POST", "/api/v1/invites", obj{"email": "chi@made-up.example.com"})
	invite, _ := w.mail.find(w.t, "chi@made-up.example.com", regexp.MustCompile(`(https?://\S+/invite/\S+)`))
	w.opensLink(invite)
	w.base.do("", "POST", "/api/v1/invites/check", obj{"token": tail(invite)})
	w.marks = append(w.marks, tail(invite))
}

// notifies has one notification arrive and one refused by the relay.
func (w *walk) notifies() {
	w.t.Helper()
	server := str(w.ana.ok("GET", "/api/v1/push/config", nil), "relay_server")
	handle := (&system{t: w.t, url: w.relayURL}).must("", "POST", "/v1/handles", obj{"platform": "fcm", "token": "made-up-phone", "server": server})
	w.ana.ok("POST", "/api/v1/devices", obj{"provider": "relay", "token": handle, "name": "made-up phone"})
	w.marks = append(w.marks, str(handle, "handle"))
	until := func(what string, done func() bool) {
		w.t.Helper()
		for late := time.Now().Add(20 * time.Second); !done(); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(late) {
				w.t.Fatalf("%s: not in 20 s:\n%s", what, w.log.String())
			}
		}
	}
	w.ana.posts("made-up title", "made-up text")
	until("a notification arrives", func() bool { return len(w.relay.Delivered()) > 0 })
	w.away.Store(true)
	w.ana.posts("made-up second title", "made-up text")
	until("a notification fails", func() bool { return strings.Contains(w.log.String(), "push relay answered 400") })
}

// shares uploads a file and opens it to a person, by a link and as a public
// page, which it returns.
func (w *walk) shares() (page string) {
	id, _ := w.ana.ownerUpload("made-up third title", "made-up.html", []byte("<p>made-up</p>"))
	w.ana.lets(w.bao, id, "view")
	w.bao.opens(id)
	link := str(w.ana.ok("POST", "/api/v1/artifacts/"+id+"/links", obj{"role": "view", "name": "made-up link", "send_id": "press-0001"}), "address")
	w.bao.ok("POST", "/api/v1/share-links/accept", obj{"token": link})
	here := str(w.ana.ok("POST", "/api/v1/share-hosts/here", nil), "id")
	page = str(w.ana.ok("POST", "/api/v1/artifacts/"+id+"/copies", obj{"host_id": here, "send_id": "press-0002"}), "link")
	w.marks = append(w.marks, tail(link), tail(page))
	w.opensLink(link)
	w.opensLink(page)
	w.opensLink(page + "-not-there")
	return page
}

// opensLink is somebody following a link, whatever the answer.
func (w *walk) opensLink(link string) {
	w.t.Helper()
	req, _ := http.NewRequest("GET", link, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		w.t.Fatal(err)
	}
	res.Body.Close()
}

// reportsAPage checks the line about a report: by the id in it an admin finds
// the page.
func (w *walk) reportsAPage(page string) {
	w.t.Helper()
	report, by := w.base.reports(obj{"url": page, "reason": "other", "name": "made-up reader",
		"email": "reader@made-up.example.com", "details": "made-up details"})
	line := logLine(w.t, w.log.String(), "content reported")
	for _, want := range []string{"report=" + report, `page="public page"`, "request_id=" + by} {
		if !strings.Contains(line, want) {
			w.t.Errorf("want %s in: %s", want, line)
		}
	}
	if found, _ := json.Marshal(w.ana.ok("GET", "/api/v1/reports/"+report, nil)); !strings.Contains(string(found), tail(page)) {
		w.t.Errorf("by the report's id an admin gets no page: %s", found)
	}
}

func (w *walk) companySignsIn() {
	w.t.Helper()
	w.ana.ok("POST", "/api/v1/auth/settings/change", obj{"sso": obj{"on": true, "name": "made-up company", "issuer": w.company.URL,
		"client_id": "cadenza", "client_secret": "made-up-secret", "domains": []string{"made-up.example.com"}}})
	if to, _ := w.company.signsIn(w.base, nil); strings.Contains(to, "error") {
		w.t.Fatalf("the company sign-in went to %s:\n%s", to, w.log.String())
	}
	w.company.refuses.Store(true)
	for want, more := range map[string]url.Values{
		`oauth2: \"invalid_grant\"…`: nil,
		"(access_denied)":            {"error": {"access_denied"}, "error_description": {"made-up"}},
		"(no error code)":            {"error": {"made-up words"}},
	} {
		_, by := w.company.signsIn(w.base, more)
		if lines := logOf(w.log.String(), by); by == "" || !strings.Contains(lines, want) {
			w.t.Errorf("want %s for the request %q, got: %s", want, by, lines)
		}
	}
}

// failsToStore uploads a file where the server has no folder for it.
func (w *walk) failsToStore() {
	w.t.Helper()
	if err := os.RemoveAll(filepath.Join(w.base.dir, "data", "blobs", "tmp")); err != nil {
		w.t.Fatal(err)
	}
	status, by, address := w.ana.put("made-up-second.html", []byte("made-up bytes"))
	if status != http.StatusInternalServerError {
		w.t.Fatalf("a file that can't be stored: %d", status)
	}
	line := logLine(w.t, w.log.String(), "an uploaded file could not be stored")
	// Windows says it in its own words.
	cause := strings.Contains(line, "no such file or directory") || strings.Contains(line, "cannot find the path")
	if !cause || !strings.Contains(line, "request_id="+by) {
		w.t.Errorf("want the cause and the request %s in: %s", by, line)
	}
	_, signature, _ := strings.Cut(address, "?")
	w.marks = append(w.marks, signature)
}

// logOf is every line of log about one request.
func logOf(log, request string) string {
	var b strings.Builder
	for line := range strings.Lines(log) {
		if strings.Contains(line, "request_id="+request) {
			b.WriteString(line)
		}
	}
	return b.String()
}
