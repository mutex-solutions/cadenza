package hostclient

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// host is a fake share host: it records what it was sent and answers as a
// Cadenza server would.
type host struct {
	*httptest.Server
	got     map[string]string // path → body
	auth    string
	put     string
	failing int
	body    string // the error body when failing; a refused key when empty
}

func newHost(t *testing.T) *host {
	h := &host{got: map[string]string{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/incoming/uploads", func(w http.ResponseWriter, r *http.Request) {
		h.record(r)
		_ = json.NewEncoder(w).Encode(files.UploadResponse{Uploads: []files.Upload{{SHA256: "ab", URL: h.URL + "/put", Method: "PUT"}}})
	})
	mux.HandleFunc("PUT /put", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		h.put = string(b)
	})
	mux.HandleFunc("GET /src", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("bytes")) })
	mux.HandleFunc("/api/v1/incoming/copies/", func(w http.ResponseWriter, r *http.Request) {
		h.record(r)
		if h.failing != 0 {
			w.WriteHeader(h.failing)
			body := h.body
			if body == "" {
				body = `{"error":{"kind":"unauthorized","message":"bad key"}}`
			}
			_, _ = w.Write([]byte(body))
			return
		}
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_ = json.NewEncoder(w).Encode(sharing.IncomingCopyOutput{ID: "c_1", Link: "https://h.test/p/x", State: "public"})
	})
	mux.HandleFunc("POST /api/v1/incoming/copies", func(w http.ResponseWriter, r *http.Request) {
		h.record(r)
		_ = json.NewEncoder(w).Encode(sharing.IncomingCopyOutput{ID: "c_1", Link: "https://h.test/p/x", State: "public"})
	})
	h.Server = httptest.NewServer(mux)
	t.Cleanup(h.Close)
	return h
}

func (h *host) record(r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	h.got[r.Method+" "+r.URL.Path] = string(b)
	h.auth = r.Header.Get("Authorization")
}

// A host that keeps the ids of copies says so when asked what to upload,
// also with no files; one that doesn't say it keeps none.
func TestUploadTellsWhetherTheHostKeepsIDs(t *testing.T) {
	for body, want := range map[string]bool{`{"uploads":[],"existing":[],"keeps_ids":true}`: true, `{"uploads":[],"existing":[]}`: false} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if b, _ := io.ReadAll(r.Body); string(b) != `{"files":[]}` {
				t.Errorf("asked %s", b)
			}
			_, _ = w.Write([]byte(body))
		}))
		got, err := New(nil, "test").Upload(context.Background(), sharing.Conn{URL: srv.URL, Key: "k"}, nil)
		srv.Close()
		if err != nil || got != want {
			t.Fatalf("%s: keeps ids %v, %v", body, got, err)
		}
	}
}

// Calls go to the host's incoming paths with the key, in the contract's JSON.
func TestCallsTheHost(t *testing.T) {
	h := newHost(t)
	c := New(nil, "test")
	conn := sharing.Conn{URL: h.URL + "/", Key: "cz_hk_k"}
	ctx := context.Background()
	if _, err := c.Upload(ctx, conn, []sharing.FileSource{{Ref: media.FileRef{SHA256: "ab"}, URL: h.URL + "/src"}}); err != nil {
		t.Fatal(err)
	}
	if h.put != "bytes" || !strings.Contains(h.got["POST /api/v1/incoming/uploads"], `"sha256":"ab"`) {
		t.Fatalf("upload: put %q, asked %q", h.put, h.got["POST /api/v1/incoming/uploads"])
	}
	out, err := c.Create(ctx, conn, sharing.IncomingCopy{Audience: "public", Content: sharing.CopyContent{Title: "T", Version: 1}})
	if err != nil || out.ID != "c_1" || h.auth != "Bearer cz_hk_k" || !strings.Contains(h.got["POST /api/v1/incoming/copies"], `"title":"T"`) {
		t.Fatalf("create %+v %v %q", out, err, h.auth)
	}
	if _, err := c.Update(ctx, conn, "c_1", sharing.IncomingCopy{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Remove(ctx, conn, "c_1"); err != nil {
		t.Fatal(err)
	}
	if _, ok := h.got["DELETE /api/v1/incoming/copies/c_1"]; !ok {
		t.Fatalf("remove went to %v", h.got)
	}
}

// A share host's JSON answer is bounded: a huge body is refused, never
// buffered whole.
func TestHostAnswerTooLarge(t *testing.T) {
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"`+strings.Repeat("x", maxResponseBody)+`"}`)
	}))
	defer h.Close()
	_, err := New(nil, "test").Create(context.Background(), sharing.Conn{URL: h.URL, Key: "k"}, sharing.IncomingCopy{})
	if !kernel.Is(err, kernel.KindUnavailable) || !strings.Contains(err.Error(), "larger") {
		t.Fatalf("a huge answer from the host: %v", err)
	}
}

// Upload copies no more files than were offered, whatever the host asks for.
func TestUploadListIsCapped(t *testing.T) {
	var puts atomic.Int32
	var base string
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case pathUploads:
			_ = json.NewEncoder(w).Encode(files.UploadResponse{Uploads: []files.Upload{
				{SHA256: "ab", URL: base + "/put", Method: http.MethodPut},
				{SHA256: "ab", URL: base + "/put", Method: http.MethodPut},
			}})
		case "/src":
			_, _ = w.Write([]byte("bytes"))
		case "/put":
			puts.Add(1)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer h.Close()
	base = h.URL
	src := sharing.FileSource{Ref: media.FileRef{SHA256: "ab"}, URL: h.URL + "/src"}
	_, err := New(nil, "test").Upload(context.Background(), sharing.Conn{URL: h.URL, Key: "k"}, []sharing.FileSource{src})
	if !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("more uploads than files offered: %v", err)
	}
	if puts.Load() != 0 {
		t.Fatalf("copied %d files for a request of one", puts.Load())
	}
}

// The host's errors keep their kind, except a refused key, which is this
// server's problem to fix, not the person's sign-in.
func TestTheLogHasNoWordsOfTheHost(t *testing.T) {
	h := newHost(t)
	h.failing, h.body = http.StatusNotFound, `{"error":{"kind":"not_found","message":"nobody is @made-up","fix":"ask made-up"}}`
	err := New(nil, "test").Remove(t.Context(), sharing.Conn{URL: h.URL, Key: "k"}, "c_1")
	if got := kernel.LogText(err); !strings.Contains(err.Error(), "@made-up") || got != "the source answered 404 Not Found" {
		t.Fatalf("the log says %q of %v", got, err)
	}
}

func TestHostErrors(t *testing.T) {
	h := newHost(t)
	h.failing = http.StatusUnauthorized
	err := New(nil, "test").Remove(context.Background(), sharing.Conn{URL: h.URL, Key: "k"}, "c_1")
	if !kernel.Is(err, kernel.KindForbidden) || !strings.Contains(err.Error(), "it was disconnected there") {
		t.Fatalf("refused key: %v", err)
	}
	if strings.Contains(err.Error(), "key") {
		t.Fatalf("a refused key talks about keys: %v", err)
	}
	if _, refused := errors.AsType[*sharing.KeyRefused](err); !refused {
		t.Fatalf("a refused key is not marked as one: %v", err)
	}
	h.failing = http.StatusBadGateway
	_, err = New(nil, "test").Update(context.Background(), sharing.Conn{URL: h.URL, Key: "k"}, "c_1", sharing.IncomingCopy{})
	if !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("an answer with a kind keeps it: %v", err)
	}
	h.failing, h.body = http.StatusTooManyRequests, `{"error":{"kind":"rate_limited","message":"too many attempts","fix":"try again in 7 s","retry_after":7}}`
	err = New(nil, "test").Remove(context.Background(), sharing.Conn{URL: h.URL, Key: "k"}, "c_1")
	var ke *kernel.Error
	if !errors.As(err, &ke) || ke.Kind != kernel.KindRateLimited || ke.RetryAfter != 7*time.Second {
		t.Fatalf("a rate limit keeps its wait: %v", err)
	}
	h.failing, h.body = http.StatusNotFound, `{"error":{"kind":"not_found","message":"nobody is @x","reason":"nobody"}}`
	_, err = New(nil, "test").Update(context.Background(), sharing.Conn{URL: h.URL, Key: "k"}, "c_1", sharing.IncomingCopy{})
	if !kernel.Is(err, kernel.KindNotFound) || !kernel.HasReason(err, kernel.ReasonNobody) {
		t.Fatalf("a reason is kept: %v", err)
	}
	h.failing, h.body = http.StatusServiceUnavailable, `{"error":{"kind":"unavailable","message":"the database is away","reason":"database_away"}}`
	_, err = New(nil, "test").Update(context.Background(), sharing.Conn{URL: h.URL, Key: "k"}, "c_1", sharing.IncomingCopy{})
	if !kernel.Is(err, kernel.KindUnavailable) || kernel.DatabaseAway(err) {
		t.Fatalf("the source's database counts as this server's: %v", err)
	}
	err = New(nil, "test").Remove(context.Background(), sharing.Conn{URL: "http://127.0.0.1:1", Key: "k"}, "c_1")
	if !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("unreachable: %v", err)
	}
}

// Only Cadenza's own pages say a copy is gone or taken down: not a page that
// is up or moved, nor a proxy that lost its server or blocks the page.
func TestCheckLink(t *testing.T) {
	own := http.Header{"X-Robots-Tag": {"noindex, nofollow"}}
	for name, c := range map[string]struct {
		status int
		header http.Header
		body   string
		want   sharing.LinkState
	}{
		"removed":        {http.StatusNotFound, own, "", sharing.LinkGone},
		"hidden":         {http.StatusNotFound, http.Header{"X-Robots-Tag": own["X-Robots-Tag"], "Cadenza-Copy-State": {"hidden"}}, "", sharing.LinkHidden},
		"switched off":   {http.StatusForbidden, http.Header{"X-Robots-Tag": own["X-Robots-Tag"], "Cadenza-Copy-State": {"off"}}, "", sharing.LinkShut},
		"online":         {http.StatusOK, own, "", sharing.LinkUp},
		"for a person":   {http.StatusUnauthorized, own, "", sharing.LinkUp},
		"too many":       {http.StatusTooManyRequests, own, "", sharing.LinkUnknown},
		"a proxy's 200":  {http.StatusOK, nil, "back soon", sharing.LinkUnknown},
		"a proxy's 401":  {http.StatusUnauthorized, nil, "", sharing.LinkUnknown},
		"taken down":     {http.StatusUnavailableForLegalReasons, nil, `<a href="https://h.test/report/counter?id=rp_1">`, sharing.LinkTakenDown},
		"a proxy's 451":  {http.StatusUnavailableForLegalReasons, nil, "blocked in your country", sharing.LinkUnknown},
		"a proxy's 404":  {http.StatusNotFound, nil, "", sharing.LinkUnknown},
		"sent elsewhere": {http.StatusFound, http.Header{"Location": {"/missing"}}, "", sharing.LinkUnknown},
	} {
		h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/p/x" {
				w.Header().Set("X-Robots-Tag", "noindex")
				w.WriteHeader(http.StatusNotFound)
				return
			}
			if r.Header.Get("Cadenza-Copy") != "c_1" {
				t.Errorf("%s: the copy was named %q", name, r.Header.Get("Cadenza-Copy"))
			}
			for k, v := range c.header {
				w.Header()[k] = v
			}
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		}))
		got, err := New(nil, "test").CheckLink(context.Background(), h.URL+"/p/x", "c_1")
		h.Close()
		if err != nil || got != c.want {
			t.Errorf("%s: %d %v, want %d", name, got, err, c.want)
		}
	}
	if got, err := New(nil, "test").CheckLink(context.Background(), "http://127.0.0.1:1/p/x", ""); got != sharing.LinkUnknown || !kernel.Is(err, kernel.KindUnavailable) {
		t.Errorf("unreachable: %d %v", got, err)
	}
}

// The host says how the key's account appears there; one from before answers
// not found, which the caller tells from a host that can't be reached.
func TestAsksTheHostForTheHandle(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/incoming/handle" || r.Header.Get("Authorization") != "Bearer cz_hk_k" {
			w.WriteHeader(http.StatusNotFound) // as every Cadenza answers a call it doesn't know
			_, _ = w.Write([]byte(`{"error":{"kind":"not_found","message":"no such API call"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"suggested":"mai","suggested_from":"email","server":"h.test"}`))
	}))
	defer srv.Close()
	got, err := New(nil, "test").SourceHandle(context.Background(), sharing.Conn{URL: srv.URL, Key: "cz_hk_k"})
	if err != nil || got != (sharing.SourceHandle{Suggested: "mai", SuggestedFrom: "email", Server: "h.test"}) {
		t.Fatalf("%+v, %v", got, err)
	}
	if _, err := New(nil, "test").SourceHandle(context.Background(), sharing.Conn{URL: srv.URL + "/old", Key: "cz_hk_k"}); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a host from before: %v", err)
	}
}

// What a host is able to do is what it says itself; one that refuses the
// question or names nothing is older and can do none of it.
func TestAsksWhatTheHostCan(t *testing.T) {
	for answer, want := range map[string]sharing.ShareHostCan{
		`{"uploads":[],"existing":[],"keeps_ids":true,"sets_pages":true,"tells_people":true}`: {SetPages: true, Tell: true},
		`{"uploads":[],"existing":[],"matches_email":true}`:                                   {MatchEmail: true},
		`{"uploads":[],"existing":[],"sets_pages":true,"no_mail":true}`:                       {SetPages: true, NoMail: true},
		`{"uploads":[],"existing":[],"copy_links":true}`:                                      {CopyLinks: true},
		`{"uploads":[],"existing":[],"keeps_ids":true}`:                                       {},
		`{"error":{"kind":"invalid","message":"send 1 to 100 files, got 0"}}`:                 {},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if strings.Contains(answer, "error") {
				w.WriteHeader(http.StatusBadRequest)
			}
			_, _ = w.Write([]byte(answer))
		}))
		got, err := New(nil, "test").Can(context.Background(), sharing.Conn{URL: srv.URL, Key: "k"})
		srv.Close()
		if err != nil || got != want {
			t.Errorf("%s: %+v %v, want %+v", answer, got, err, want)
		}
	}
}

// Telling somebody about a page asks its host, which knows the accounts.
func TestTellsThroughTheHost(t *testing.T) {
	var path, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		path, body = r.Method+" "+r.URL.Path, string(b)
		_, _ = w.Write([]byte(`{"to":"@bao","state":"sent","no_mail":true}`))
	}))
	defer srv.Close()
	got, err := New(nil, "test").TellPage(context.Background(), sharing.Conn{URL: srv.URL, Key: "k"}, "c_1", sharing.PageTellInput{To: "@bao", As: "ana"})
	if err != nil || got != (sharing.PageTold{To: "@bao", State: "sent", NoMail: true}) || path != "POST /api/v1/incoming/copies/c_1/tell" || body != `{"to":"@bao","as":"ana"}` {
		t.Errorf("%+v %v after %s %s", got, err, path, body)
	}
}

// A copy's link is shown and given to agents, so only the address of a copy's
// page is kept of what a host says.
func TestKeepsOnlyALinkToACopysPage(t *testing.T) {
	for link, keep := range map[string]bool{
		"https://h.test/p/x-1": true, "http://192.168.1.5:8080/s/x_2": true,
		"": false, "/p/x": false, "javascript:x()": false, "cadenza://add-source?url=https://h.test": false,
		"https://h.test/login": false, "https://h.test/p/x/y": false, "https://a:b@h.test/p/x": false, "https:///p/x": false,
	} {
		srv := source(t, "", sharing.IncomingCopyOutput{ID: "c_1", Link: link, State: "public"})
		c, conn, ctx := New(nil, "test"), sharing.Conn{URL: srv.URL}, context.Background()
		made, err1 := c.Create(ctx, conn, sharing.IncomingCopy{})
		updated, err2 := c.Update(ctx, conn, "c_1", sharing.IncomingCopy{})
		set, err3 := c.SetPage(ctx, conn, "c_1", sharing.IncomingCopySet{})
		want := ""
		if keep {
			want = link
		}
		if err := errors.Join(err1, err2, err3); err != nil || made.Link != want || updated.Link != want || set.Link != want {
			t.Errorf("%q: kept %q, %q, %q (%v)", link, made.Link, updated.Link, set.Link, err)
		}
	}
}
