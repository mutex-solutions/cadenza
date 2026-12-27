package mcphttp_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/mcphttp"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
)

func TestTraceOverMCPNamesPeopleByHandleOnly(t *testing.T) {
	_, srv, key := setupDeps(t, func(e *testkit.Env, _ *mcphttp.Deps) {
		owner, _ := e.Public(t)
		e.Handle(t, owner, "ana")
	})
	cs := connect(t, srv.URL, key)
	out, isErr := call(t, cs, "post", map[string]any{"title": "Plan", "template": "note", "data": map[string]any{"body": "x"}})
	var post spec.ShowOutput
	if isErr || json.Unmarshal([]byte(out), &post) != nil {
		t.Fatal(out)
	}
	out, isErr = call(t, cs, "trace", map[string]any{"artifact": post.ThreadID})
	if isErr || !strings.Contains(out, `"person":{"handle":"ana"}`) || strings.Contains(out, `""`) {
		t.Error(out)
	}
}
