package cli

import (
	"errors"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/cli/prepare"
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
	return unnamedAgent
}

// unnamedAgent is the name of an agent that gives none.
const unnamedAgent = "other"

// warnUnnamed says that --session came without --agent-name, before the agent
// goes on under a name and misses the answers of this session.
func (a *App) warnUnnamed(command string, args []string) {
	f, err := parseCommandFlags(command, args)
	if err != nil || f.str("session") == "" || f.str("agent-name") != "" || a.Getenv("CADENZA_AGENT") != "" || detectAgent(a.Getenv) != unnamedAgent {
		return
	}
	a.notice("--session without --agent-name is a session of its own: pass --agent-name NAME with it, the same each time, or a command under a name won't get this one's answers")
}

// askedUnnamed is err of a wait for id under a name, and says how to wait when
// this computer used the same --session without --agent-name too.
func (c *client) askedUnnamed(err error, id string) error {
	var e *kernel.Error
	if !hintID(id) || !errors.As(err, &e) || e.Kind != kernel.KindForbidden && e.Kind != kernel.KindNotFound ||
		c.sess.Agent == unnamedAgent || c.a.loadSessionKey(c.server, unnamedAgent, c.sess.ID) == "" {
		return err
	}
	session := prepare.ShellQuote(c.sess.ID)
	return e.WithFix("if you asked with --session %s alone, run `cadenza wait %s --session %s` without --agent-name; else %s", session, id, session, e.Fix)
}

func orDefault(v, def string) string {
	if v != "" {
		return v
	}
	return def
}
