package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// The session id each agent sets for its commands is the session, with the
// agent's own name; what the caller passes or sets for Cadenza wins over it.
func TestSessionFromTheAgentsEnvironment(t *testing.T) {
	for _, v := range []struct{ env, agent string }{
		{"CLAUDE_CODE_SESSION_ID", "claude-code"},
		{"CODEX_THREAD_ID", "codex"},
		{"GEMINI_SESSION_ID", "gemini"},
		{"HERMES_SESSION_ID", "hermes"},
		{"CADENZA_OPENCODE_SESSION", "opencode"},
		{"DSH_SESSION_ID", "dsh"},
	} {
		for _, c := range []struct {
			name string
			args []string
			env  map[string]string
			want agentSession
		}{
			{"variable alone", nil, nil, agentSession{Agent: v.agent, ID: "from-agent"}},
			{"CADENZA_SESSION", nil, map[string]string{"CADENZA_SESSION": "mine"}, agentSession{Agent: v.agent, ID: "mine"}},
			{"--session", []string{"--session", "flag"}, map[string]string{"CADENZA_SESSION": "mine"}, agentSession{Agent: v.agent, ID: "flag"}},
			{"--agent-name", []string{"--agent-name", "Aider"}, nil, agentSession{Agent: "aider", ID: "from-agent"}},
		} {
			a := &App{Getenv: func(k string) string {
				if k == v.env {
					return "from-agent"
				}
				return c.env[k]
			}}
			f, err := parseCommandFlags("post", c.args)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := a.resolveSession(f); err != nil || got != c.want {
				t.Errorf("%s, %s: got %+v, %v; want %+v", v.env, c.name, got, err, c.want)
			}
		}
	}
}

func TestNoSessionNamesTheAgentsThatSetOne(t *testing.T) {
	a := &App{Getenv: func(string) string { return "" }}
	f, err := parseCommandFlags("post", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.resolveSession(f)
	var ke *kernel.Error
	if !errors.As(err, &ke) || !strings.Contains(ke.Fix, "Claude Code, Codex, Gemini and DeepSeek Harness set one automatically, OpenCode after `cadenza setup`") {
		t.Errorf("got %v", err)
	}
	if ke != nil && !strings.Contains(ke.Fix, "for example: --session my-notes --agent-name me") {
		t.Errorf("no example for a person typing it: %s", ke.Fix)
	}
}

// OpenCode sets OPENCODE for its commands but no session id: without the
// plugin the error says exactly what to run.
func TestOpencodeWithoutThePluginSaysWhatToRun(t *testing.T) {
	a := &App{Getenv: func(k string) string { return map[string]string{"OPENCODE": "1"}[k] }}
	f, err := parseCommandFlags("post", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.resolveSession(f)
	var ke *kernel.Error
	if !errors.As(err, &ke) || !strings.Contains(ke.Fix, "run `cadenza setup --agent opencode`, then quit OpenCode and start it again") {
		t.Errorf("got %v", err)
	}
	f.values["session"] = []string{"mine"}
	if got, err := a.resolveSession(f); err != nil || got != (agentSession{Agent: "opencode", ID: "mine"}) {
		t.Errorf("--session: %+v, %v", got, err)
	}
}
