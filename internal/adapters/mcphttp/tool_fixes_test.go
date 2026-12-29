package mcphttp_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
)

func TestToolFixes(t *testing.T) {
	_, srv, key := setup(t)
	cs := connect(t, srv.URL, key)
	check := func(name string, args map[string]any, want string) {
		t.Helper()
		got, failed := call(t, cs, name, args)
		if !failed || !strings.Contains(got, want) || strings.Contains(got, "--") || strings.Contains(got, "cadenza ") {
			t.Errorf("%s want %s: %s", name, want, got)
		}
	}
	ref := media.FileRef{Name: "a.txt", Size: 10, Type: "text/plain", SHA256: strings.Repeat("a", 64)}
	check("post", map[string]any{"title": "Plan", "file_refs": []media.FileRef{ref}}, "upload tool")
	check("post", map[string]any{"title": "Plan", "files": []string{"a.txt"}}, "file_refs")
	check("ask", map[string]any{"text": "Ready?", "at": "x"}, `"post_id"`)
	check("post", map[string]any{"title": "Plan", "data": map[string]string{"$pages": "x"}}, "example")
	block := map[string]any{"name": "task-list", "use_for": "Tasks", "fields": []map[string]string{{"name": "task", "type": "text"}}, "sample": map[string]string{"task": "x"}}
	check("add-template", map[string]any{"definition": block}, "html")
	for _, n := range []int{0, -1} {
		check("trace", map[string]any{"artifact": "t_" + strings.Repeat("a", 26), "before": n}, "next")
	}
}
