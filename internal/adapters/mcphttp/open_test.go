package mcphttp_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// A cloud agent lists what exists and opens it over /mcp: readable work
// comes back, anything else becomes an access request, hidden is not found.
func TestListAndOpenOverMCP(t *testing.T) {
	e, srv, cloudKey := setup(t)
	ctx := context.Background()
	owner, _ := e.Owner(t)
	_, author := e.Session(t, e.Machine(t, "vm0"), "author")
	ref := e.UploadAs(t, author, "shot.webp", media.TypeWebP, []byte("pixels"))
	show, err := e.Library.Show(ctx, author, library.ShowInput{Title: "Checkout", RetryID: "r1", Attachments: []library.AttachmentInput{{File: &ref}}})
	if err != nil {
		t.Fatal(err)
	}
	secret, _ := e.Library.Show(ctx, author, library.ShowInput{Title: "Secret", NewThread: true, RetryID: "r2", Attachments: []library.AttachmentInput{{File: &ref}}})
	if err := e.Permission.SetArtifactAccess(ctx, owner, secret.ThreadID, permission.ArtifactAccessInput{Hidden: true}); err != nil {
		t.Fatal(err)
	}
	cs := connect(t, srv.URL, cloudKey)
	if out, isErr := call(t, cs, "list", map[string]any{}); isErr || !strings.Contains(out, show.ThreadID) || strings.Contains(out, secret.ThreadID) {
		t.Fatalf("list: %s", out)
	}
	out, isErr := call(t, cs, "open", map[string]any{"artifact": "Checkout", "reason": "style"})
	if isErr || !strings.Contains(out, `"status":"waiting"`) {
		t.Fatalf("open: %s", out)
	}
	if out, isErr := call(t, cs, "open", map[string]any{"artifact": secret.ThreadID}); !isErr || !strings.Contains(out, "not found") {
		t.Fatalf("hidden: %s", out)
	}
	if _, err := e.Permission.SetLevel(ctx, owner, spec.LevelAllAgents); err != nil {
		t.Fatal(err)
	}
	out, isErr = call(t, cs, "open", map[string]any{"artifact": show.ThreadID})
	if isErr || !strings.Contains(out, `"status":"readable"`) || !strings.Contains(out, "shot.webp") {
		t.Fatalf("readable at level 3: %s", out)
	}
}

func TestOpenMarkdownOverMCP(t *testing.T) {
	_, srv, key := setup(t)
	cs := connect(t, srv.URL, key)
	var show spec.ShowOutput
	for _, text := range []string{"First", "Next"} {
		out, isErr := call(t, cs, "post", map[string]any{"title": "Notes", "thread_id": show.ThreadID,
			"summary": "**" + text + "**", "template": "note", "data": map[string]string{"body": "*" + text + "*"}})
		if isErr || json.Unmarshal([]byte(out), &show) != nil {
			t.Fatalf("post: %s", out)
		}
	}
	out, isErr := call(t, cs, "open", map[string]any{"artifact": show.ThreadID})
	if isErr || strings.Contains(out, `"summary_html":`) || strings.Contains(out, `"html":`) {
		t.Fatalf("open without HTML: %s", out)
	}
	for _, want := range []string{`"summary":"**First**"`, `"summary":"**Next**"`, `"md":"*First*"`, `"md":"*Next*"`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s: %s", want, out)
		}
	}
	out, isErr = call(t, cs, "open", map[string]any{"artifact": show.ThreadID, "html": true})
	if isErr || strings.Count(out, `"summary_html":`) != 2 || strings.Count(out, `"html":`) != 2 {
		t.Fatalf("open with HTML: %s", out)
	}
}
