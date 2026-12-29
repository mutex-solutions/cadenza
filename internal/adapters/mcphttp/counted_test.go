package mcphttp_test

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/mcphttp"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// An agent that writes in a loop is stopped over MCP as over the HTTP API: each
// tool that writes counts for its session, and the agent reads when to go on.
// Reading stays free.
func TestWritesOverMCPAreCounted(t *testing.T) {
	left, session := 1, ""
	_, srv, sk := setupDeps(t, func(_ *testkit.Env, d *mcphttp.Deps) {
		d.AllowWrite = func(id string) error {
			session = id
			if left--; left < 0 {
				return kernel.RateLimited(40 * time.Second)
			}
			return nil
		}
	})
	cs := connect(t, srv.URL, sk)
	if out, failed := call(t, cs, "post", map[string]any{"title": "One", "template": "note", "data": map[string]any{"body": "First."}}); failed {
		t.Fatalf("a post within the limit: %s", out)
	}
	if session == "" {
		t.Fatal("the write was counted for no session")
	}
	writes := map[string]map[string]any{
		"post":         {"title": "Two", "template": "note", "data": map[string]any{"body": "Second."}},
		"ask":          {"text": "Go on?"},
		"withdraw":     {"ids": []string{"q_1"}},
		"reply":        {"reply_id": "r_1", "text": "Yes."},
		"done":         {"thread_id": "t_1"},
		"comment":      {"artifact": "t_1", "text": "hello"},
		"draw":         {"artifact": "t_1", "base_version": 1},
		"note-save":    {"artifact": "t_1", "base_version": 1, "body": "new"},
		"archive":      {"artifact": "t_1"},
		"share":        {"artifact": "t_1"},
		"add-template": {"definition": map[string]any{"name": "x"}},
		"upload":       {"files": []map[string]any{{"sha256": strings.Repeat("a", 64), "size": 1, "type": "image/png", "name": "a.png"}}},
	}
	for tool, args := range writes {
		if out, failed := call(t, cs, tool, args); !failed || !strings.Contains(out, "try again in 40 s") {
			t.Errorf("%s over the limit: %s", tool, out)
		}
	}
	if out, failed := call(t, cs, "list", map[string]any{}); failed {
		t.Fatalf("reading was limited: %s", out)
	}
}

func TestAcknowledgementsCountAsWrites(t *testing.T) {
	for _, name := range []string{"inbox", "question", "post", "open"} {
		t.Run(name, func(t *testing.T) {
			var limited atomic.Bool
			w := newHeldWait(t, func(_ *testkit.Env, d *mcphttp.Deps) {
				d.AllowWrite = func(string) error {
					if limited.Load() {
						return kernel.RateLimited(40 * time.Second)
					}
					return nil
				}
			})
			cs := connect(t, w.url, w.key)
			limited.Store(true)
			if out, failed := call(t, cs, "inbox", map[string]any{}); failed {
				t.Fatalf("empty inbox was limited: %s", out)
			}
			tool, args := acknowledgementCall(t, w, name)
			w.answer(t)
			if out, failed := call(t, cs, tool, args); !failed || !strings.Contains(out, "try again in 40 s") {
				t.Errorf("%s did not report the write limit", name)
			}
			limited.Store(false)
			if name == "open" {
				if out, failed := call(t, cs, tool, args); failed || !strings.Contains(out, `"status":"readable"`) {
					t.Fatalf("open after the limit: %s", out)
				}
			}
			if out, failed := call(t, cs, "inbox", map[string]any{}); failed || !strings.Contains(out, w.replyID) {
				t.Error("answer not available after the limit")
			}
		})
	}
}

func acknowledgementCall(t *testing.T, w *heldWait, name string) (string, map[string]any) {
	t.Helper()
	switch name {
	case "post", "question":
		if name == "post" {
			w.onPost(t)
		}
		return "wait", map[string]any{"question_id": w.id}
	case "open":
		owner, _ := w.e.Owner(t)
		list, err := w.e.Library.Inbox(t.Context(), owner, false)
		if err != nil {
			t.Fatal(err)
		}
		return "open", map[string]any{"artifact": list.Threads[0].ID}
	default:
		return "inbox", map[string]any{}
	}
}

// Opening what the agent can't read asks for access, which is a write.
func TestAskingForAccessOverMCPIsCounted(t *testing.T) {
	e, srv, key := setupDeps(t, func(_ *testkit.Env, d *mcphttp.Deps) {
		d.AllowWrite = func(string) error { return kernel.RateLimited(40 * time.Second) }
	})
	_, author := e.Session(t, e.Machine(t, "vm0"), "author")
	ref := e.UploadAs(t, author, "shot.webp", media.TypeWebP, []byte("pixels"))
	show, err := e.Library.Show(context.Background(), author, library.ShowInput{Title: "Checkout", RetryID: "r1", Attachments: []library.AttachmentInput{{File: &ref}}})
	if err != nil {
		t.Fatal(err)
	}
	out, failed := call(t, connect(t, srv.URL, key), "open", map[string]any{"artifact": show.ThreadID, "reason": "style"})
	if !failed || !strings.Contains(out, "try again in 40 s") {
		t.Fatalf("asking for access over the limit: %s", out)
	}
}

// Reading or saving one template counts for the account, whichever session asks,
// as on the HTTP API. The list doesn't.
func TestTemplatesReadOverMCPCountForTheAccount(t *testing.T) {
	var asked []string
	_, srv, sk := setupDeps(t, func(_ *testkit.Env, d *mcphttp.Deps) {
		d.AllowAccount = func(owner kernel.OwnerID, endpoint string) error {
			asked = append(asked, endpoint)
			if owner == "" || len(asked) > 1 {
				return kernel.RateLimited(40 * time.Second)
			}
			return nil
		}
	})
	cs := connect(t, srv.URL, sk)
	if out, failed := call(t, cs, "templates", map[string]any{}); failed || len(asked) != 0 {
		t.Fatalf("the list: %s, counted %v", out, asked)
	}
	if out, failed := call(t, cs, "templates", map[string]any{"name": "note"}); failed {
		t.Fatalf("a template within the limit: %s", out)
	}
	if out, failed := call(t, cs, "templates", map[string]any{"name": "note"}); !failed || !strings.Contains(out, "try again in 40 s") {
		t.Fatalf("a template over the limit: %s", out)
	}
	if out, failed := call(t, cs, "add-template", map[string]any{"definition": map[string]any{"name": "x"}}); !failed || !strings.Contains(out, "try again in 40 s") {
		t.Fatalf("saving over the limit: %s", out)
	}
	if want := []string{"template", "template", "add-template"}; !slices.Equal(asked, want) {
		t.Errorf("counted %v, want %v", asked, want)
	}
}
