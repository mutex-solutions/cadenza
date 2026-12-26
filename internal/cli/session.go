package cli

import (
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

type agentSession struct {
	Agent string
	ID    string
}

// knownSessionVars are environment variables agents set for the commands
// they run (verified: Claude Code documents CLAUDE_CODE_SESSION_ID; Codex
// sets CODEX_THREAD_ID; Gemini sets GEMINI_SESSION_ID for hooks; DeepSeek
// Harness sets DSH_SESSION_ID for every shell command). OpenCode sets none:
// the plugin `cadenza setup` installs does.
var knownSessionVars = []struct{ env, agent string }{
	{"CLAUDE_CODE_SESSION_ID", "claude-code"},
	{"CODEX_THREAD_ID", "codex"},
	{"GEMINI_SESSION_ID", "gemini"},
	{"HERMES_SESSION_ID", "hermes"},
	{opencodeSessionEnv, "opencode"},
	{"DSH_SESSION_ID", "dsh"},
}

// resolveSession finds the agent session: an explicit
// --session or CADENZA_SESSION first, then a known agent variable, then the
// one `cadenza mcp` made for its client. With none it refuses rather than guess, because a guessed id would not
// survive the agent resuming.
func (a *App) resolveSession(f *flags) (agentSession, error) {
	agent := strings.ToLower(f.str("agent-name"))
	if agent == "" {
		agent = strings.ToLower(a.Getenv("CADENZA_AGENT"))
	}
	if id := f.str("session"); id != "" {
		return agentSession{Agent: orDefault(agent, detectAgent(a.Getenv)), ID: id}, nil
	}
	if id := a.Getenv("CADENZA_SESSION"); id != "" {
		return agentSession{Agent: orDefault(agent, detectAgent(a.Getenv)), ID: id}, nil
	}
	for _, v := range knownSessionVars {
		if id := a.Getenv(v.env); id != "" {
			return agentSession{Agent: orDefault(agent, v.agent), ID: id}, nil
		}
	}
	if own := a.mcpSession.Load(); own != nil {
		return agentSession{Agent: orDefault(agent, own.Agent), ID: own.ID}, nil
	}
	if a.Getenv(opencodeEnv) != "" {
		return agentSession{}, kernel.Invalid("OpenCode did not say which session this is: it needs Cadenza's plugin").
			WithFix("run `" + opencodeSetup + "`, then quit OpenCode and start it again; or pass --session <your session id> and --agent-name opencode, the same each time")
	}
	return agentSession{}, kernel.Invalid("no agent session id found").
		WithFix("pass --session <your session id> and --agent-name <your name>, the same each time (by hand, for example: --session my-notes --agent-name me), or set CADENZA_SESSION and CADENZA_AGENT; Claude Code, Codex, Gemini and DeepSeek Harness set one automatically, OpenCode after `cadenza setup`")
}

func detectAgent(getenv func(string) string) string {
	for _, v := range knownSessionVars {
		if getenv(v.env) != "" {
			return v.agent
		}
	}
	if getenv(opencodeEnv) != "" {
		return agentOpencode
	}
	return "other"
}

func orDefault(v, def string) string {
	if v != "" {
		return v
	}
	return def
}
