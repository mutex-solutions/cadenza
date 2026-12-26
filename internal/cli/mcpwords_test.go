package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The short answers reach an agent over MCP too, in words of tools and with
// <, > and & as they are.
func TestMistakesOverMCPSayWhatToDo(t *testing.T) {
	w := newWorld(t)
	w.login()
	delete(w.env, "CLAUDE_CODE_SESSION_ID")
	cs, _ := w.mcpClient("Claude Desktop")
	note := map[string]any{"title": "Plan", "template": "note", "data": map[string]any{"body": "x"}, "questions": []any{map[string]any{"text": "One?"}}}
	tool(t, cs, "post", note)
	art := firstArtifact(tool(t, cs, "artifacts", nil))

	if got := tool(t, cs, "done", map[string]any{"thread_id": art}); !strings.Contains(got, "1 question still waits") ||
		!strings.Contains(got, `call wait with \"question_id\"`) || strings.Contains(got, "`cadenza") {
		t.Errorf("done: %s", got)
	}
	if got := tool(t, cs, "templates", map[string]any{"name": "web-page"}); !strings.Contains(got, "<!doctype html>") || strings.Contains(got, `\u003c`) {
		t.Errorf("web-page: %.200s", got)
	}
	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"wait", map[string]any{"question_id": art}, art + " is an artifact"},
		{"post", map[string]any{"title": "P", "template": "note", "data": map[string]any{"body": "x", "$questions": []any{"Ship?"}}}, "question 1 is plain text"},
		{"post", map[string]any{"title": "P", "template": "note", "data": map[string]any{"body": "x"}, "questions": []any{map[string]any{"text": "One?"}, "Ship?"}}, "question 2 is plain text"},
	} {
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: c.tool, Arguments: c.args})
		must(t, err)
		if got := res.Content[0].(*mcp.TextContent).Text; !res.IsError || !strings.Contains(got, c.want) {
			t.Errorf("%s: %s", c.tool, got)
		}
	}
}
