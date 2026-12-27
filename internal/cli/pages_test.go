package cli

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

const pagesWithPicture = `{"$pages": [
  {"id": "start", "title": "Start", "blocks": [{"name": "intro", "block": "text", "value": "See the [shot](#shots/after)."}]},
  {"id": "shots", "title": "Shots", "blocks": [{"name": "after", "block": "image", "label": "After", "value": {"file": "./after.png"}}]}]}`

// postedPages is the view of the pages in a thread's first post.
func postedPages(t *testing.T, w *world, thread string) template.View {
	t.Helper()
	tv, err := w.Library.ThreadView(context.Background(), w.owner, thread)
	if err != nil {
		t.Fatal(err)
	}
	att := tv.Posts[0].Attachments
	if len(att) != 1 || att[0].Template != template.LayoutName {
		t.Fatalf("attachments = %+v", att)
	}
	var v template.View
	if err := json.Unmarshal(att[0].Data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// Pages take files as templates do: the CLI uploads the picture a block names.
func TestPostPagesUploadsTheirFiles(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("after.png", pngBytes(t, 40, 30))
	w.writeFile("pages.json", []byte(pagesWithPicture))
	show := w.mustRun("post", "--title", "Shots", "--data", "@pages.json")
	v := postedPages(t, w, show["thread"].(string))
	if len(v.Pages) != 2 || len(template.ViewFiles(mustJSON(t, v))) != 1 {
		t.Fatalf("view = %+v", v)
	}
}

// The MCP post tool of `cadenza mcp` takes pages as data with no template.
func TestLocalMCPPostsPages(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("after.png", pngBytes(t, 40, 30))
	var data map[string]any
	if err := json.Unmarshal([]byte(pagesWithPicture), &data); err != nil {
		t.Fatal(err)
	}
	b := &localBackend{a: w.app(io.Discard), f: &flags{values: map[string][]string{}, bools: map[string]bool{}}}
	out, err := b.Show(context.Background(), mcptools.ShowArgs{Title: "Shots", Data: data})
	if err != nil {
		t.Fatal(err)
	}
	raw := mustJSON(t, out)
	var shown spec.ShowOutput
	if err := json.Unmarshal(raw, &shown); err != nil || shown.ThreadID == "" {
		t.Fatalf("post answered %s", raw)
	}
	if v := postedPages(t, w, shown.ThreadID); len(v.Pages) != 2 {
		t.Fatalf("view = %+v", v)
	}
}

func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A server from before pages is never sent them: nothing is uploaded, and
// the fix says what to do.
func TestPostPagesToAnOlderServer(t *testing.T) {
	for server, refused := range map[string]bool{"0.3.3": true, "0.3.4": true, "0.3.5": false, "0.4.0": false, "dev": false,
		"v0.3.3-43-g05ab2949": false, "v0.3.3-43-g05ab2949-dirty": false, "<b>x</b>": false} {
		f := newFakeAPI(t)
		f.answer("GET /api/v1/version", spec.Version{Server: server})
		f.answer("POST /api/v1/posts", spec.ShowOutput{ThreadID: "t_1", PostID: "p_1"})
		res := f.run("", "post", "--title", "Review", "--data", template.LayoutExample)
		if refused != (res.code != 0) {
			t.Fatalf("server %s: exit %d: %s", server, res.code, res.errOut.String())
		}
		if !refused {
			var in spec.ShowInput
			f.body("POST /api/v1/posts", &in)
			if len(in.Attachments) != 1 || in.Attachments[0].Template != template.LayoutName || in.Attachments[0].Version != template.LayoutVersion ||
				!template.IsLayout(in.Attachments[0].Data) {
				t.Fatalf("server %s: sent %+v", server, in.Attachments)
			}
			continue
		}
		if got := res.errOut.String(); !strings.Contains(got, "this server ("+server+") can't show pages") || !strings.Contains(got, "upgrade it to 0.3.5 or newer") {
			t.Errorf("stderr: %s", got)
		}
		if f.called("POST /api/v1/posts") != 0 {
			t.Error("pages were sent to a server that can't show them")
		}
	}
}

// Problems in pages are found before any call to the server.
func TestPostPagesChecksBeforeAnyCall(t *testing.T) {
	f := newFakeAPI(t)
	res := f.run("", "post", "--title", "Review", "--data", `{"$pages": [{"id": "a", "title": "A", "blocks": [{"block": "paragraph", "value": "x"}]}]}`)
	if res.code == 0 || !strings.Contains(res.errOut.String(), `unknown block \"paragraph\"`) || len(f.calls) != 0 {
		t.Fatalf("exit %d, calls %v: %s", res.code, f.calls, res.errOut.String())
	}
}

// `cadenza open` names pages as pages, never by the name they are stored under.
func TestHumanPages(t *testing.T) {
	view, err := json.Marshal(map[string]any{"template": "@pages", "version": 1,
		"slots": []any{map[string]any{"name": "steps", "block": "text", "label": "Plan / Steps", "heading": "Steps", "value": map[string]string{"md": "Do it."}}},
		"pages": []any{map[string]any{"id": "plan", "title": "Plan", "slots": []string{"steps"}}}})
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	_ = human(&b, opened{Status: "readable", Version: 1, Post: &spec.PostView{ID: "p_1", Title: "Review", Attachments: []spec.AttachmentView{
		{Index: 0, Template: "@pages", Version: 1, Data: view}}}})
	want := "      - pages\n        # Plan\n\n        Steps\n        Do it.\n"
	if !strings.Contains(b.String(), want) {
		t.Fatalf("got\n%swant\n%s", b.String(), want)
	}
}

func TestBlockNeedsNewServer(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/version", spec.Version{Server: "0.3.13"})
	r := f.run(`{"name":"week-card","html":"Card","sample":{}}`, "add-template", "-")
	if r.code == 0 || !strings.Contains(r.errOut.String(), "ask your human to update") || f.called("POST /api/v1/templates") != 0 {
		t.Fatalf("older server: calls %v", f.calls)
	}
}
