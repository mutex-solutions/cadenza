package cli

import (
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func TestRemoteKeyEscapesControls(t *testing.T) {
	w, f := newWorld(t), newFakeAPI(t)
	must(t, w.app(io.Discard).saveConfig(&Config{Server: f.srv.URL, MachineName: "test"}, "machine-key"))
	const key = "sample\u009b\u009d\u202e\x7f"
	f.answer("POST /api/v1/sessions", map[string]string{"session_key": key})
	out, code := w.run("mcp", "--remote")
	eq(t, "exit", code, 0)
	var got remoteMCP
	must(t, json.Unmarshal([]byte(out), &got))
	eq(t, "header", got.Headers["Authorization"], "Bearer "+key)
	if strings.ContainsAny(out, "\u009b\u009d\u202e\x7f") {
		t.Fatal("raw controls in JSON")
	}
}
