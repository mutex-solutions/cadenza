// Fixes worded for the command line name tools and arguments over MCP.

package mcptools

import (
	"errors"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestFixesNameToolsAndArguments(t *testing.T) {
	for in, want := range map[string]string{
		"run `cadenza list` to see what exists, or `cadenza artifacts` for the ones you can continue":           "call list to see what exists, or artifacts for the ones you can continue",
		"run `cadenza open t_1 --reason \"…\"` to ask the owner, or post without --artifact to start a new one": `call open with "artifact": "t_1" and "reason": "…" to ask the owner, or call post with "new_thread": true to start a new one`,
		"run `cadenza open <id>` again to ask":                                         `call open with "artifact": "<id>" again to ask`,
		`add --if-yes "<what you do on yes>" and --if-no "<what you do on no>"`:        `pass "if_yes" "<what you do on yes>" and "if_no" "<what you do on no>"`,
		"use --to <host> to publish, or --to-person <email|@handle> to send":           `use "to": a name from hosts to publish, or "to_person": an email or @handle to send`,
		"leave out --choice, or leave out --review":                                    `leave out "choices", or leave out "review"`,
		"run `cadenza hosts` to see the names":                                         "call hosts to see the names",
		"run `cadenza login <server-url>` to pair it again":                            "run `cadenza login <server-url>` to pair it again",
		"pass --session <id>, or run cadenza inside an agent that sets its session id": "pass --session <id>, or run cadenza inside an agent that sets its session id",
		"reply to comments with `cadenza reply <id> <text>` when done":                 "reply to comments with the reply tool when done",
		"upload it first: cadenza does this for you; retry the command":                "send its bytes to storage, then make this call again",
	} {
		if got := toolFix(in); got != want {
			t.Errorf("%s\n got %s\nwant %s", in, got, want)
		}
	}
}

func TestOnlyTheFixIsReworded(t *testing.T) {
	err := kernel.NotFound("no template named %q", "--why").WithFix("run `cadenza templates` to list them")
	text := Result(nil, err).Content[0].(*mcp.TextContent).Text
	if text != `no template named "--why" (fix: call templates to list them)` {
		t.Errorf("got %s", text)
	}
	if text := Result(nil, errors.New("plain --why")).Content[0].(*mcp.TextContent).Text; text != "plain --why" {
		t.Errorf("got %s", text)
	}
}
