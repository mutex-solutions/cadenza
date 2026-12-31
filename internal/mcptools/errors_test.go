// Fixes worded for the command line name tools and arguments over MCP.

package mcptools

import (
	"errors"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestFixesNameToolsAndArguments(t *testing.T) {
	for in, want := range map[string]string{
		"read what happened: cadenza wait q_1":                                                        `read what happened: call wait with "question_id": "q_1"`,
		"add --about <post id>, or leave out --at":                                                    `pass "post_id": "p_…", or leave out "at"`,
		"run `cadenza list` to see what exists, or `cadenza artifacts` for the ones you can continue": "call list to see what exists, or artifacts for the ones you can continue",
		"run `cadenza open t_1 --reason \"…\"` to ask the owner":                                      `call open with "artifact": "t_1", "reason": "…" to ask the owner`,
		"ask your human: `cadenza open t_1 --edit --reason \"…\"` (CLI 0.3.5 or newer; `cadenza upgrade` updates an older one); or post without --artifact, which starts a new artifact": `ask your human: call open with "artifact": "t_1", "edit": true, "reason": "…"; or call post with "new_thread": true to start a new artifact`,
		"run `cadenza open t_1` (CLI 0.3.5 or newer; `cadenza upgrade` updates an older one), bring the changes of version 9 into yours, then post again":                                `call open with "artifact": "t_1", bring the changes of version 9 into yours, then call post again with "base_version": 9`,
		"go on without them, or ask again: `cadenza open t_1 --edit`":                                                                                                        `go on without them, or ask again: call open with "artifact": "t_1", "edit": true`,
		"then ask your human again in a new artifact: `cadenza ask \"…\" --why \"…\" --if-yes \"…\" --if-no \"…\"`":                                                          `then ask your human again in a new artifact: call ask with "text", "why", "if_yes" and "if_no"`,
		"run `cadenza open <id>` again to ask":                                                                                                                               `call open with "artifact": "<id>" again to ask`,
		`add --if-yes "<what you do on yes>" and --if-no "<what you do on no>"`:                                                                                              `pass "if_yes" "<what you do on yes>" and "if_no" "<what you do on no>"`,
		"use --to <host> to publish, or --to-person <email|@handle> to send":                                                                                                 `use "to": a name from hosts to publish, or "to_person": an email or @handle to send`,
		"leave out --choice, or leave out --review":                                                                                                                          `leave out "choices", or leave out "review"`,
		"1 question still waits for your human: run `cadenza wait p_1` for the answers, or take them back with `cadenza withdraw p_1`":                                       `1 question still waits for your human: call wait with "question_id": "p_1" for the answers, or take them back with call withdraw with "ids": ["p_1"]`,
		"run `cadenza templates` to list them, or post the file itself: `cadenza post --title \"…\" report.md`":                                                              "call templates to list them, or call post with your file and no template",
		"run `cadenza hosts` to see the names":                                                                                                                               "call hosts to see the names",
		"run `cadenza login <server-url>` to pair it again":                                                                                                                  "run `cadenza login <server-url>` to pair it again",
		"pass --session <id>, or run cadenza inside an agent that sets its session id":                                                                                       "pass --session <id>, or run cadenza inside an agent that sets its session id",
		"reply to comments with `cadenza reply <id> <text>` when done":                                                                                                       "reply to comments with the reply tool when done",
		"upload it first: cadenza does this for you; retry the command":                                                                                                      "send its bytes to storage, then make this call again",
		"post a new version with `cadenza post --artifact t_1`. The owner sent 1 note.":                                                                                      `post a new version with post and "thread_id": "t_1". The owner sent 1 note.`,
		"Changes requested: address every comment and note below, then post a new version of each with `cadenza post --artifact <id>`: t_1 and t_2. The owner sent 2 notes.": `Changes requested: address every comment and note below, then call post once for each of these artifacts, with its id as "thread_id": t_1 and t_2. The owner sent 2 notes.`,
		"The owner sent 200 comments. That is only the first part: run `cadenza inbox` again for the rest.":                                                                  "The owner sent 200 comments. That is only the first part: call inbox again for the rest.",
		"choose one place; leave out --to to send it to the person, or leave out --to-person to publish it":                                                                  `choose one place; leave out "to" to send it to the person, or leave out "to_person" to publish it`,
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

func TestToolPairingHintWithOrWithoutBackticks(t *testing.T) {
	for _, fix := range []string{"run `cadenza login <server-url>`", "sign in again with cadenza login"} {
		err := kernel.Unauthorized("not paired").WithFix("%s", fix)
		if got := errorText(err); got != "not paired (fix: ask your human to pair this machine with the server again)" {
			t.Errorf("%q: %s", fix, got)
		}
	}
}

func TestOutdatedToolAsksForAnUpdate(t *testing.T) {
	msg, fix := spec.OutdatedCLI("0.3.22", "0.3.23", "0.3.23")
	err := &kernel.Error{Kind: kernel.KindOutdated, Msg: msg, Fix: fix}
	if got := errorText(err); got != msg+" (fix: ask your human to update the local CLI and reconnect)" {
		t.Errorf("outdated: %s", got)
	}
}
