package mcphttp_test

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/mcphttp"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A call that waits keeps its request until it ends, so a large one is refused
// before it is held, whatever it waits for. Other calls may be larger.
func TestALargeRequestDoesNotWait(t *testing.T) {
	var held atomic.Int64
	e, srv, sk := setupDeps(t, func(_ *testkit.Env, d *mcphttp.Deps) {
		d.HoldOpen = func(kernel.OwnerID) (func(), error) { held.Add(1); return func() {}, nil }
	})
	cs := connect(t, srv.URL, sk)
	asked, _ := call(t, cs, "ask", map[string]any{"why": "w", "text": "Which?", "choices": []string{"a", "b"}})
	question := regexp.MustCompile(`q_[a-z2-7]+`).FindString(asked)
	posted, _ := call(t, cs, "post", map[string]any{"title": "Plan", "template": "note", "data": map[string]string{"body": "x"},
		"questions": []map[string]any{{"text": "One?"}}})
	post := regexp.MustCompile(`p_[a-z2-7]+`).FindString(posted)
	_, author := e.Session(t, e.Machine(t, "vm0"), "author")
	ref := e.UploadAs(t, author, "shot.webp", media.TypeWebP, []byte("pixels"))
	show, err := e.Library.Show(context.Background(), author, library.ShowInput{Title: "Checkout", RetryID: "r1", Attachments: []library.AttachmentInput{{File: &ref}}})
	if err != nil {
		t.Fatal(err)
	}
	// request is one call of size bytes in all.
	request := func(name, args string, size int) string {
		body := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s,"_meta":{"note":""}}}`, name, args)
		return strings.Replace(body, `"note":"`, `"note":"`+strings.Repeat("a", size-len(body)), 1)
	}
	send := func(name, args string, size int) string {
		status, said := rawWith(t, http.MethodPost, srv.URL, sk, request(name, args, size), nil)
		if status != http.StatusOK {
			t.Errorf("%s: HTTP %d: %.200s", name, status, said)
		}
		return said
	}
	const most = 64 << 10
	for what, args := range map[string]string{"a question": `{"question_id":"` + question + `","seconds":1}`, "a post": `{"question_id":"` + post + `","seconds":1}`} {
		held.Store(0)
		if said := send("wait", args, most+1); !strings.Contains(said, `"isError":true`) || !strings.Contains(said, "up to 64 KB") || held.Load() != 0 {
			t.Errorf("%s: %d held: %.300s", what, held.Load(), said)
		}
		if said := send("wait", args, most); strings.Contains(said, `"isError":true`) || held.Load() != 1 {
			t.Errorf("%s, small enough: %d held: %.300s", what, held.Load(), said)
		}
	}
	held.Store(0)
	open := `{"artifact":"` + show.ThreadID + `","reason":"style","seconds":1}`
	if said := send("open", open, most+1); !strings.Contains(said, "up to 64 KB") || held.Load() != 0 {
		t.Errorf("access: %d held: %.300s", held.Load(), said)
	}
	if said := send("open", open, most); !strings.Contains(said, `waiting`) || held.Load() != 1 {
		t.Errorf("access, small enough: %d held: %.300s", held.Load(), said)
	}
	if said := send("list", `{}`, 1<<20); strings.Contains(said, `"isError":true`) {
		t.Errorf("a call that doesn't wait: %.300s", said)
	}
}
