package e2e

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestMCPPostRetriesAcrossTransports(t *testing.T) {
	onEachDB(t, nil, checkMCPPostRetries)
}

func checkMCPPostRetries(t *testing.T, s *system) {
	s.env["CLAUDE_CODE_SESSION_ID"] = "e2e-session"
	s.mustCadenza("login", s.url)
	for _, tc := range []struct {
		title, oldID string
		remoteFirst  bool
	}{
		{"Plan", "", false}, {"Other", "", true},
		// The ids sent by the two transports before they shared a retry id.
		{"Legacy local", "cli-ef3dc4dcb4151ad936a708f0", true},
		{"Legacy remote", "auto-f38ae7d740e05b54bdd33e1d", false},
	} {
		args := map[string]any{"title": tc.title, "template": "note", "data": map[string]any{"body": "Hello"}}
		var original, remote string
		if tc.oldID != "" {
			original = s.mustCadenza("post", "--title", tc.title, "--template", "note", "--data", `{"body":"Hello"}`, "--retry-id", tc.oldID)["thread"].(string)
		}
		if tc.title == "Other" {
			args["questions"] = []any{map[string]any{"text": "Choose", "choices": []string{"X", "Y"}}}
		}
		if tc.remoteFirst {
			remote = s.postByMCP(args)
		}
		local := s.stdioPost(args)
		if !tc.remoteFirst {
			remote = s.postByMCP(args)
		}
		if remote != local || original != "" && original != local {
			t.Errorf("%s: local %s, remote %s, original %s", tc.title, local, remote, original)
		}
	}
}

func (s *system) stdioPost(args map[string]any) string {
	t := s.t
	t.Helper()
	data, _ := json.Marshal(args)
	input := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"post","arguments":` + string(data) + `}}
`
	out, code := s.withInput(input, "mcp")
	var reply struct {
		Result struct{ Content []struct{ Text string } }
	}
	var show spec.ShowOutput
	for line := range strings.Lines(out) {
		if err := json.Unmarshal([]byte(line), &reply); err != nil {
			t.Fatal(err)
		}
	}
	if code != 0 || len(reply.Result.Content) != 1 || json.Unmarshal([]byte(reply.Result.Content[0].Text), &show) != nil || show.ThreadID == "" {
		t.Fatalf("stdio: %s %s", out, s.stderr.String())
	}
	return show.ThreadID
}
