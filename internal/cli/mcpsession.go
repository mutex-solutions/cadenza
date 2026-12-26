package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Most MCP clients name no session and give their agent no way to. One
// `cadenza mcp` serves one client, so it can be the session itself: a new one
// each time it starts, named after the client. It may do what any new session
// on this computer may, and takes over nothing from an earlier one.

// maxAgentName is how much of an agent's name the server keeps.
const maxAgentName = 32

// ownSession makes the session of this process on the client's first call,
// when the client has said its name.
func (a *App) ownSession(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		if method == "tools/call" && a.mcpSession.Load() == nil {
			name := ""
			if ss, ok := req.GetSession().(*mcp.ServerSession); ok {
				if p := ss.InitializeParams(); p != nil && p.ClientInfo != nil {
					name = p.ClientInfo.Name
				}
			}
			a.mcpSession.CompareAndSwap(nil, &agentSession{Agent: clientAgent(name), ID: kernel.NewID("mcp")})
		}
		return next(ctx, method, req)
	}
}

// forgetOwnSession removes the saved key of this process's session: nothing
// can use it any more.
func (a *App) forgetOwnSession(f *flags) {
	if a.mcpSession.Load() == nil {
		return
	}
	sess, err := a.resolveSession(f)
	if err != nil || sess.ID != a.mcpSession.Load().ID {
		return // the client named a session of its own, which goes on
	}
	cfg, _, err := a.loadConfig(f.str("server"))
	if err != nil {
		return
	}
	p, err := a.sessionKeyPath(cfg.Server, sess.Agent, sess.ID)
	if err != nil {
		return
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(a.errText(), "cadenza: could not remove the session key %s: %v\n", p, err)
	}
}

// clientAgent is the agent name for an MCP client's name: a known agent's
// for its variants ("codex-mcp-client" is codex), else the name in lower case
// without spaces.
func clientAgent(client string) string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("._-", r) {
			return unicode.ToLower(r)
		}
		return '-'
	}, strings.TrimSpace(client))
	name = strings.Trim(name, "-")
	known := []string{"cursor"}
	for _, v := range knownSessionVars {
		known = append(known, v.agent)
	}
	for _, k := range known {
		if name == k || strings.HasPrefix(name, k+"-") {
			return k
		}
	}
	if r := []rune(name); len(r) > maxAgentName {
		name = strings.Trim(string(r[:maxAgentName]), "-")
	}
	return orDefault(name, "other")
}
