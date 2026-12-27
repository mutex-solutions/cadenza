package permit_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/permit"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

var home = keywire.Context{Server: "https://cadenza.example", Account: "o_abcdefghijklmnopqrstuvwx23", Machine: "m_abcdefghijklmnopqrstuvwx45"}

type trip func(*http.Request) (*http.Response, error)

func (f trip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func paired(t testing.TB, at keywire.Context) *keytest.Identity {
	t.Helper()
	id := keytest.NewIdentity(1)
	if _, err := id.Pair(at); err != nil {
		t.Fatal(err)
	}
	return id
}

// answers is a relay to a server that always answers so.
func answers(t testing.TB, status int, body string) keyhelper.Relay {
	return permit.New(paired(t, home), &http.Client{Transport: trip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})})
}

// Every story, with the real loop and the real calls. Whoever has the grant is
// played here: it uses the key as the story's statements say, and ends.
func TestStoriesOfTheHelper(t *testing.T) {
	played := 0
	for _, story := range keytest.Stories() {
		story = story.Client()
		var mine []keywire.Statement
		for _, c := range story.Steps {
			if name, _ := c.Send["statement"].(string); c.Who == keytest.WhoHelper {
				s := story.Statements[strings.TrimPrefix(name, "$")]
				mine = append(mine, keywire.Statement{Op: s.Op, Uses: s.Uses, Status: s.Status, Reason: s.Reason})
			}
		}
		if len(mine) == 0 {
			continue
		}
		played++
		t.Run(story.Name, func(t *testing.T) { playHelper(t, story, mine) })
	}
	if played < 5 {
		t.Errorf("only %d stories have a helper", played)
	}
}

func playHelper(t *testing.T, story keytest.Story, mine []keywire.Statement) {
	synctest.Test(t, func(t *testing.T) {
		id := paired(t, home)
		v, _ := keytest.Example(id, home, time.Now(), story)
		for name := range story.Statements { // the helper writes its own
			delete(v, name)
			delete(v, name+"_sig")
		}
		server := story.Server(v, id.Public(), keytest.WhoHelper)
		relay := permit.New(id, &http.Client{Transport: server})
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		use, now := &keytest.Use{}, &clock{start: time.Now()}
		request := v["id"].(string)
		g := &keyhelper.Grant{ID: request, Asked: now.Now(), Deadline: now.Now().Add(10 * time.Minute), Use: use}
		p := permit.Watch(ctx, relay, g, now)
		for i, says := range mine {
			if says.Op == keywire.OpEnd {
				stop()
				count(t, use, says)
				if err := relay.End(t.Context(), request, says.Reason, says.Uses, says.Status); err != nil {
					t.Fatal(err)
				}
				continue
			}
			if i > 0 {
				count(t, use, says)
				time.Sleep(time.Second)
			}
			synctest.Wait()
		}
		stop()
		synctest.Wait()
		if err := server.Done(); err != nil {
			t.Error(err)
		}
		if got, ok := <-sealedOf(p); ok && keywire.Base64(got) != v["sealed"] && keywire.Base64(got) != v["sealed_2"] {
			t.Error("the sealed answer is another one")
		}
	})
}

// sealedOf is Sealed, or nothing when no story step gave one.
func sealedOf(p keyhelper.Permit) <-chan []byte {
	out := make(chan []byte, 1)
	select {
	case b := <-p.Sealed():
		out <- b
	default:
	}
	close(out)
	return out
}

func count(t *testing.T, use *keytest.Use, until keywire.Statement) {
	t.Helper()
	for uses, _ := use.Total(); uses < until.Uses; uses++ {
		done, err := use.Start(t.Context(), t.Context())
		if err != nil {
			t.Fatal(err)
		}
		done(until.Status)
	}
}

// heard is a server that keeps the last call.
type heard struct {
	*testing.T
	path, kind string
	post       keywire.Post
}

func (h *heard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.path, h.kind, h.post = r.Method+" "+r.URL.Path, r.Header.Get("Content-Type"), keywire.Post{}
	if err := json.NewDecoder(r.Body).Decode(&h.post); err != nil {
		h.Error(err)
	}
	_, _ = io.WriteString(w, `{"state":"closed","result":"exit","later":"a field of a later version"}`)
}

// said checks that the last call was want, signed by id just now.
func (h *heard) said(id *keytest.Identity, path string, want keywire.Statement) {
	h.Helper()
	sig, err := keywire.FromBase64(h.post.Sig)
	if err != nil || keywire.Verify(id.Public(), keywire.PrefixStatement, keywire.Signed{Body: []byte(h.post.Statement), Sig: sig}) != nil {
		h.Errorf("not signed: %v", err)
	}
	got, err := keywire.ParseStatement([]byte(h.post.Statement))
	if age := time.Now().Unix() - got.At; err != nil || age < 0 || age > 60 {
		h.Errorf("%v, signed %d s ago", err, age)
	}
	want.ID, want.Helper, want.At = "kr_1", id.ID(), got.At
	if got != want || h.path != path || h.kind != "application/json" || h.post.Request != "" {
		h.Errorf("%s (%s) %+v, want %s %+v", h.path, h.kind, got, path, want)
	}
}

// The calls over a real connection: what is sent, and where to.
func TestCallsAreSignedAndGoToThePairedServer(t *testing.T) {
	h := &heard{T: t}
	srv := httptest.NewTLSServer(h)
	defer srv.Close()
	id := keytest.NewIdentity(1)
	relay := permit.New(id, srv.Client())
	if _, err := relay.Check(t.Context(), "kr_1", 0, 0); !errors.Is(err, keyhelper.ErrNotHTTPS) || h.path != "" {
		t.Errorf("before it is paired: %v, %q", err, h.path)
	}
	if _, err := id.Pair(keywire.Context{Server: srv.URL, Account: "o_1", Machine: "m_1"}); err != nil {
		t.Fatal(err)
	}
	reply, err := relay.Check(t.Context(), "kr_1", 2, 404)
	if err != nil || reply.State != "closed" || reply.Result != "exit" {
		t.Errorf("%+v, %v", reply, err)
	}
	h.said(id, "POST /api/v1/key-requests/kr_1/check", keywire.Statement{Op: "check", Uses: 2, Status: 404})
	if err := relay.End(t.Context(), "kr_1", "echo", 3, 0); err != nil {
		t.Error(err)
	}
	h.said(id, "POST /api/v1/key-requests/kr_1/end", keywire.Statement{Op: "end", Uses: 3, Reason: "echo"})
}

// A key pair that belongs to a server without TLS says nothing to it.
type elsewhere struct {
	keyhelper.Identity
	server string
}

func (e elsewhere) Context() keywire.Context { return keywire.Context{Server: e.server} }

func TestNothingIsSentWithoutTLS(t *testing.T) {
	for _, server := range []string{"", "http://cadenza.example", "https://cadenza.example/", "https://user@cadenza.example", "HTTPS://cadenza.example"} {
		relay := permit.New(elsewhere{keytest.NewIdentity(1), server}, &http.Client{Transport: trip(func(r *http.Request) (*http.Response, error) {
			t.Errorf("%q: a call to %s", server, r.URL)
			return nil, io.EOF
		})})
		if _, err := relay.Check(t.Context(), "kr_1", 0, 0); !errors.Is(err, keyhelper.ErrNotHTTPS) {
			t.Errorf("%q: check: %v", server, err)
		}
		if err := relay.End(t.Context(), "kr_1", "exit", 0, 0); !errors.Is(err, keyhelper.ErrNotHTTPS) {
			t.Errorf("%q: end: %v", server, err)
		}
	}
}

// jar has a cookie for everybody.
type jar struct{ t *testing.T }

func (j jar) SetCookies(*url.URL, []*http.Cookie) { j.t.Error("a cookie was kept") }
func (jar) Cookies(*url.URL) []*http.Cookie {
	return []*http.Cookie{{Name: "a", Value: "b", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode}}
}

func TestRedirectsAndCookies(t *testing.T) {
	var asked []string
	hc := &http.Client{Transport: trip(func(r *http.Request) (*http.Response, error) {
		asked = append(asked, r.URL.Host)
		if r.Header.Get("Cookie") != "" {
			t.Error("a cookie was sent")
		}
		return &http.Response{StatusCode: http.StatusTemporaryRedirect, Header: http.Header{"Location": {"https://other.example/"}, "Set-Cookie": {"a=b"}},
			Body: http.NoBody, Request: r}, nil
	}), Jar: jar{t}}
	relay := permit.New(paired(t, home), hc)
	if _, err := relay.Check(t.Context(), "kr_1", 0, 0); err == nil || errors.Is(err, keyhelper.ErrGone) {
		t.Errorf("a redirect: %v", err)
	}
	if len(asked) != 1 || asked[0] != "cadenza.example" {
		t.Errorf("asked %v", asked)
	}
	if hc.CheckRedirect != nil || hc.Jar == nil {
		t.Error("the caller's client was changed")
	}
}

func TestAnswersThatGiveNothing(t *testing.T) {
	sealed := keywire.Base64(bytes.Repeat([]byte{7}, 2160))
	for name, tc := range map[string]struct {
		status int
		body   string
		gone   bool
	}{
		"not found":             {404, `{"error":{"kind":"not_found"}}`, true},
		"no such call":          {404, "404 page not found", true},
		"refused":               {403, `{"state":"live","result":""}`, false},
		"needs an update":       {409, `{"error":{"kind":"conflict","reason":"needs_update"}}`, false},
		"too many":              {429, `{}`, false},
		"broken server":         {502, "", false},
		"no content":            {204, "", false},
		"created":               {201, `{"state":"live","result":""}`, false},
		"empty":                 {200, "", false},
		"null":                  {200, "null", false},
		"a list":                {200, `[{"state":"live"}]`, false},
		"no state":              {200, `{"result":"exit"}`, false},
		"a state nobody has":    {200, `{"state":"Live"}`, false},
		"more behind it":        {200, `{"state":"live"}{}`, false},
		"cut off":               {200, `{"state":"live"`, false},
		"sealed is no base64":   {200, `{"state":"live","sealed":"a+b="}`, false},
		"sealed is a number":    {200, `{"state":"live","sealed":7}`, false},
		"far too long":          {200, `{"state":"live","sealed":"` + strings.Repeat("A", 8<<10) + `"}`, false},
		"long after its answer": {200, `{"state":"live","sealed":"` + sealed + `"}` + strings.Repeat(" ", 8<<10), false},
	} {
		reply, err := answers(t, tc.status, tc.body).Check(t.Context(), "kr_1", 0, 0)
		if err == nil || errors.Is(err, keyhelper.ErrGone) != tc.gone || reply.State != "" || reply.Result != "" || reply.Sealed != nil {
			t.Errorf("%s: %+v, %v", name, reply, err)
		}
		if err := answers(t, tc.status, tc.body).End(t.Context(), "kr_1", "exit", 0, 0); err == nil || errors.Is(err, keyhelper.ErrGone) != tc.gone {
			t.Errorf("%s: end: %v", name, err)
		}
	}
	reply, err := answers(t, 200, `{"state":"live","result":"","sealed":"`+sealed+`"}`).Check(t.Context(), "kr_1", 0, 0)
	if err != nil || reply.State != "live" || len(reply.Sealed) != 2160 {
		t.Errorf("a whole answer: %s, %d bytes, %v", reply.State, len(reply.Sealed), err)
	}
}

// endless is an answer without an end.
type endless struct{ read int }

func (e *endless) Read(p []byte) (int, error) {
	if e.read += len(p); e.read > 1<<20 {
		return 0, io.ErrUnexpectedEOF
	}
	return len(p), nil
}

func (*endless) Close() error { return nil }

func TestAnAnswerWithoutAnEndIsNotReadOn(t *testing.T) {
	body := &endless{}
	relay := permit.New(paired(t, home), &http.Client{Transport: trip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: body, Request: r}, nil
	})})
	if _, err := relay.Check(t.Context(), "kr_1", 0, 0); err == nil || body.read > 32<<10 {
		t.Errorf("%d bytes were read, %v", body.read, err)
	}
}

// Only closed is an end the server heard.
func TestEndIsDoneOnlyWhenClosed(t *testing.T) {
	for state, done := range map[string]bool{"closed": true, "waiting": false, "sent": false, "live": false, "stopping": false} {
		if err := answers(t, 200, `{"state":"`+state+`","result":""}`).End(t.Context(), "kr_1", "exit", 0, 0); (err == nil) != done {
			t.Errorf("%s: %v", state, err)
		}
	}
}

// The result is shown in a terminal. A server that lies can close, but not
// write there; and the sealed answer belongs to live alone.
func TestAnswersAreCutToWhatTheyMaySay(t *testing.T) {
	for result, want := range map[string]string{
		"refused": "refused", "just_answered": "just_answered", "": "closed", "\x1b[2J": "closed", "Refused": "closed", "a b": "closed",
		strings.Repeat("a", 32): strings.Repeat("a", 32), strings.Repeat("a", 33): "closed",
	} {
		body, err := json.Marshal(keywire.State{State: "closed", Result: result, Sealed: "AAAA"})
		if err != nil {
			t.Fatal(err)
		}
		if got, err := answers(t, 200, string(body)).Check(t.Context(), "kr_1", 0, 0); err != nil || got.Result != want || got.Sealed != nil {
			t.Errorf("%q: %+v, %v, want %q", result, got, err, want)
		}
	}
	got, err := answers(t, 200, `{"state":"waiting","result":"\u001b[2J","sealed":"AAAA"}`).Check(t.Context(), "kr_1", 0, 0)
	if err != nil || got.State != "waiting" || got.Result != "" || got.Sealed != nil {
		t.Errorf("waiting: %+v, %v", got, err)
	}
}

// What a server writes never reaches an error.
func TestErrorsDoNotRepeatTheAnswer(t *testing.T) {
	for _, status := range []int{200, 403, 500} {
		_, err := answers(t, status, `{"state":"SPOKEN","sealed":"SPOKEN"}`).Check(t.Context(), "kr_1", 0, 0)
		if err == nil || strings.Contains(err.Error(), "SPOKEN") {
			t.Errorf("%d: %v", status, err)
		}
	}
}

func TestCallsAreBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		hangs := permit.New(paired(t, home), &http.Client{Transport: trip(func(r *http.Request) (*http.Response, error) {
			select {
			case <-r.Context().Done():
				return nil, r.Context().Err()
			case <-time.After(time.Hour):
				return nil, io.EOF
			}
		})})
		for name, call := range map[string]func(context.Context) error{
			"check": func(ctx context.Context) error { _, err := hangs.Check(ctx, "kr_1", 0, 0); return err },
			"end":   func(ctx context.Context) error { return hangs.End(ctx, "kr_1", "exit", 0, 0) },
		} {
			begin := time.Now()
			if err := call(t.Context()); !errors.Is(err, context.DeadlineExceeded) || time.Since(begin) != 5*time.Second {
				t.Errorf("%s: %v after %s", name, err, time.Since(begin))
			}
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			begin = time.Now()
			if err := call(ctx); err == nil || time.Since(begin) != time.Second {
				t.Errorf("%s, cancelled: %v after %s", name, err, time.Since(begin))
			}
			cancel()
		}
	})
}

// belongs is whether an answer says only what its state may say.
func belongs(got keyhelper.CheckReply) bool {
	switch got.State {
	case "live":
		return got.Result == ""
	case "waiting", "sent", "stopping":
		return got.Result == "" && got.Sealed == nil
	case "closed":
		word := got.Result != "" && len(got.Result) <= 32 && strings.Trim(got.Result, "abcdefghijklmnopqrstuvwxyz_") == ""
		return word && got.Sealed == nil
	}
	return false
}

// FuzzAnswer: whatever a server sends, there is a state with what belongs to
// it, or an error and nothing else.
func FuzzAnswer(f *testing.F) {
	for _, body := range []string{`{"state":"live","result":"","sealed":"AAAA"}`, `{"state":"closed","result":"refused"}`, `{"state":"stopping"}`, `null`, `[`} {
		f.Add(200, body)
	}
	f.Add(404, "")
	f.Fuzz(func(t *testing.T, status int, body string) {
		got, err := answers(t, status, body).Check(t.Context(), "kr_1", 0, 0)
		if gone := errors.Is(err, keyhelper.ErrGone); gone != (status == http.StatusNotFound) {
			t.Errorf("status %d: %v", status, err)
		}
		if err != nil {
			if got.State != "" || got.Result != "" || got.Sealed != nil {
				t.Errorf("%+v beside %v", got, err)
			}
			return
		}
		if status != http.StatusOK || len(body) > 8<<10 || !belongs(got) {
			t.Errorf("status %d, %d bytes gave %+v", status, len(body), got)
		}
	})
}
