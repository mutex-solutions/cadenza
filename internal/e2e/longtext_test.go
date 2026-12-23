package e2e

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// postByMCP posts through the server's own MCP endpoint, as an agent with
// nothing installed does, and returns the artifact.
func (s *system) postByMCP(args map[string]any) string {
	s.t.Helper()
	remote := s.mustCadenza("mcp", "--remote")
	call, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "post", "arguments": args}})
	req, _ := http.NewRequest("POST", remote["url"].(string), bytes.NewReader(call))
	req.Header.Set("Authorization", remote["headers"].(map[string]any)["Authorization"].(string))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var out struct {
		Result struct {
			Content []struct{ Text string }
		}
	}
	var show spec.ShowOutput
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Result.Content) != 1 ||
		json.Unmarshal([]byte(out.Result.Content[0].Text), &show) != nil {
		s.t.Fatalf("post by MCP: %d %.300s", res.StatusCode, raw)
	}
	return show.ThreadID
}

// note is the text of an artifact's first version, a note.
func (s *system) note(id string) template.Markdown {
	s.t.Helper()
	var v struct {
		Slots []struct{ Value template.Markdown }
	}
	if err := json.Unmarshal(s.firstPost(id).Attachments[0].Data, &v); err != nil || len(v.Slots) != 1 {
		s.t.Fatalf("%s is not a note: %v", id, err)
	}
	return v.Slots[0].Value
}

// The longest Markdown file is the same note from the CLI and from MCP, is
// read whole, and stays whole when its account moves to another server.
func TestLongestTextFileIsReadWhole(t *testing.T) {
	a, b := start(t), start(t)
	a.mustCadenza("login", a.url)
	const head, end = "# Hand-off\n\n[the site](https://a.example)\n\n", "THE-END"
	text := head + strings.Repeat("chữ ", (template.MaxDocumentChars-len(head)-len(end))/4) + end
	a.file("handoff.md", []byte(text))
	id := a.mustCadenza("post", "--title", "Hand-off", "handoff.md")["thread"].(string)

	note := a.note(id)
	if note.MD != text || !strings.Contains(note.HTML, `<a href="https://a.example"`) || !strings.HasSuffix(strings.TrimSpace(note.HTML), end+"</p>") {
		t.Fatalf("the note is %d of %d bytes: %.300s", len(note.MD), len(text), note.HTML)
	}
	byMCP := a.postByMCP(map[string]any{"title": "Hand-off", "template": "note", "data": map[string]any{"body": text}})
	if a.note(byMCP) != note {
		t.Error("MCP made another note than the CLI")
	}
	if out, code := a.cadenza("open", id); code != spec.ExitOK || !strings.Contains(out, end) {
		t.Errorf("open: exit %d, %d bytes: %s", code, len(out), a.stderr.String())
	}
	a.moveAccount(b)
	if b.note(id) != note {
		t.Error("the note changed when its account moved")
	}
}
