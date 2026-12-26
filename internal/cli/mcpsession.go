package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"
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

// endSessionTimeout is how long a program that ends waits for the server.
const endSessionTimeout = 3 * time.Second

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

// ownKey is a key this process's session got from one server.
type ownKey struct {
	sess agentSession
	key  string
}

// keepOwnKey remembers the key c just got if it is of this process's session.
func (a *App) keepOwnKey(c *client) {
	if own := a.mcpSession.Load(); own != nil && own.ID == c.sess.ID {
		a.mcpKeys.Store(c.server, ownKey{sess: c.sess, key: c.sessionKey})
	}
}

// endOwnSession ends this process's session on every server it used: nothing
// can use it any more, so the owner must not be able to send it an answer.
// Its files go first, in case the client ends the program meanwhile. A server
// that is away or too old to be told ends the session once it is unused for
// long enough, as any other.
func (a *App) endOwnSession(ctx context.Context) {
	a.mcpKeys.Range(func(k, v any) bool {
		server, own := k.(string), v.(ownKey) //nolint:forcetypeassert // keepOwnKey stores only these
		key, _ := a.sessionKeyPath(server, own.sess.Agent, own.sess.ID)
		lock, _ := a.sessionLockPath(server, own.sess.Agent, own.sess.ID)
		for _, p := range []string{key, lock} {
			if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
				fmt.Fprintf(a.errText(), "cadenza: could not remove %s: %v\n", p, err)
			}
		}
		ctx, cancel := context.WithTimeout(ctx, endSessionTimeout)
		defer cancel()
		_ = a.do(ctx, server, "session-end", nil, nil, own.key, nil, nil)
		return true
	})
}

// stopWith ends the calls that still run when ctx is done: the SDK waits for
// them and doesn't tell them.
func stopWith(ctx context.Context) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(callCtx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			callCtx, cancel := context.WithCancel(callCtx)
			defer cancel()
			defer context.AfterFunc(ctx, cancel)()
			return next(callCtx, method, req)
		}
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
