package mcphttp_test

import (
	"context"
	"strings"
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
