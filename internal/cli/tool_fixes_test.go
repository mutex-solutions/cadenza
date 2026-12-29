package cli

import (
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestToolFixes(t *testing.T) {
	w := newWorld(t)
	w.login()
	cs, _ := w.mcpClient("test")
	check := func(name string, args map[string]any, want string) {
		t.Helper()
		res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
		must(t, err)
		got, failed := res.Content[0].(*mcp.TextContent).Text, res.IsError
		if !failed || !strings.Contains(got, want) || strings.Contains(got, "--") || strings.Contains(got, "cadenza ") {
			t.Errorf("%s want %s: %s", name, want, got)
		}
	}
	check("post", map[string]any{"title": "Plan", "file_refs": []any{map[string]any{"name": "a.txt", "size": 10, "type": "text/plain", "sha256": strings.Repeat("a", 64)}}}, "files")
	check("post", map[string]any{"title": "", "thread_id": "t_1", "template": "note", "data": map[string]string{"body": "x"}}, `"title"`)
	check("ask", map[string]any{"text": "Ready?", "at": "x"}, `"at"`)
	check("post", map[string]any{"title": "Plan", "data": map[string]string{"$pages": "x"}}, "example")
	check("add-template", map[string]any{"definition": map[string]any{"name": "task-list", "use_for": "Tasks", "fields": []any{map[string]string{"name": "task", "type": "text"}}, "sample": map[string]string{"task": "x"}}}, "html")
	for _, n := range []int{0, -1} {
		check("trace", map[string]any{"artifact": "t_" + strings.Repeat("a", 26), "before": n}, "next")
	}
}
