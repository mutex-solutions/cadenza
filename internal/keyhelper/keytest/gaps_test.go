package keytest_test

import (
	"context"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// What the parts are tested against must notice each of these, or a wrong
// part passes.
func TestServerFindsAWrongCall(t *testing.T) {
	story := keytest.StoryNamed("refused")
	for name, c := range map[string]struct{ method, path, body string }{
		"another method":          {"GET", "/api/v1/key-requests/$id/refuse", ""},
		"another request":         {"POST", "/api/v1/key-requests/kr_other/refuse", ""},
		"a body where none is":    {"POST", "/api/v1/key-requests/$id/refuse", "{}"},
		"another call altogether": {"POST", "/api/v1/key-requests/$id/stop", ""},
	} {
		v, id := example(story)
		server := story.Server(v, id.Public(), keytest.WhoOwner)
		w := httptest.NewRecorder()
		path := strings.Replace(c.path, "$id", v["id"].(string), 1)
		server.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), c.method, path, strings.NewReader(c.body)))
		if w.Code != http.StatusInternalServerError {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
}

func TestStandInsRememberAMistakeAndTheirEnd(t *testing.T) {
	story := keytest.StoryNamed("refused")
	v, id := example(story)
	server := story.Server(v, id.Public(), "nobody")
	w := httptest.NewRecorder()
	server.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "GET", "/x", nil))
	if w.Code != http.StatusInternalServerError || server.Done() == nil {
		t.Errorf("a call after the end: %d, %v", w.Code, server.Done())
	}
	helper := keytest.Talk{}.Helper(v)
	if r := helper.Do(t.Context(), keywire.Control{Op: "hello"}); r.OK || r.Why == "" || helper.Done() == nil {
		t.Errorf("a message after the end: %+v, %v", r, helper.Done())
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r, err := http.NewRequestWithContext(ctx, "GET", "https://cadenza.example/x", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res, err := server.RoundTrip(r); !errors.Is(err, context.Canceled) {
		if res != nil {
			res.Body.Close()
		}
		t.Errorf("a call that was given up is answered: %v", err)
	}
	mine, theirs := net.Pipe()
	if err := helper.Open(t.Context(), "kr_1", theirs); err != nil {
		t.Fatal(err)
	}
	if _, err := mine.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Errorf("a connection nobody takes stays open: %v", err)
	}
}

func TestReplayFindsAnotherValueKindOrLength(t *testing.T) {
	story := keytest.StoryNamed("a key, from pairing to the end")
	for name, wrong := range map[string]func(string) string{
		"another request": func(b string) string {
			return strings.Replace(b, `"requests":[{"id":"kr_`, `"requests":[{"id":"kr_x`, 1)
		},
		"another kind": func(b string) string { return strings.Replace(b, `"kind":"conflict"`, `"kind":"invalid"`, 1) },
		"one too many": func(b string) string { return strings.Replace(b, `"requests":[`, `"requests":[{"id":"kr_x"},`, 1) },
		"an empty value": func(b string) string {
			return strings.Replace(b, `"server":"https://cadenza.example"`, `"server":""`, 1)
		},
		"one too few": func(b string) string { return strings.Replace(b, `"helpers":[{`, `"helpers":[],"x":[{`, 1) },
	} {
		v, id := example(story)
		call := over(t, story.Server(v, id.Public()))
		mine := maps.Clone(v)
		if name == "an empty value" {
			delete(mine, "server") // the replaying side learns it from the answer
		}
		if err := story.Replay(mine, func(c keytest.Call) (int, []byte) {
			status, body := call(c)
			return status, []byte(wrong(string(body)))
		}); err == nil {
			t.Errorf("%s is not found", name)
		}
	}
}

// Only the newest request says how the last one ended; until it ends, nobody does.
func TestUseForgetsTheLastStatusWhenANewRequestStarts(t *testing.T) {
	use := &keytest.Use{}
	first, err := use.Start(t.Context(), t.Context())
	if err != nil {
		t.Fatal(err)
	}
	first(200)
	second, err := use.Start(t.Context(), t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n, last := use.Total(); n != 2 || last != 0 {
		t.Errorf("%d uses, last %d", n, last)
	}
	second(404)
	first(500)
	if _, last := use.Total(); last != 404 {
		t.Errorf("last %d", last)
	}
}
