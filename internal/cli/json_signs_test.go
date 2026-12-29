package cli

import (
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/mcptools"
)

// `--json` and an MCP result write the same words the same way.
func TestJSONOutputAndMCPResultsAgree(t *testing.T) {
	v := map[string]string{"title": "a\x1b\x7f\u009b\u202e\u2028\u200e\ufeff\U000e0061 می\u200cخواهم 👩\u200d👧 <b>"}
	var out strings.Builder
	if err := (&App{Stdout: &out, JSON: true}).print(v); err != nil {
		t.Fatal(err)
	}
	text, ok := mcptools.Result(v, nil).Content[0].(*mcp.TextContent)
	if !ok || strings.TrimSpace(out.String()) != text.Text {
		t.Errorf("--json writes %+q\nMCP writes %+q", out.String(), text.Text)
	}
}
