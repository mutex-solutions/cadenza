package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/cli"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// proxied is a server behind a proxy that answers by itself while the server
// restarts. The agent knows only the proxy's address.
type proxied struct {
	*system
	proxy  *httptest.Server
	page   http.HandlerFunc // what the proxy says while the server is away
	away   bool
	onHold func()   // runs when an agent's wait reaches the proxy
	posts  []string // the calls that change something and reached the server
}

func startProxied(t *testing.T) *proxied {
	p := &proxied{system: start(t)}
	p.proxy = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/wait") && p.onHold != nil {
			held := p.onHold
			p.onHold = nil
			held()
		}
		if p.away {
			p.page(w, r)
			return
		}
		if r.Method == http.MethodPost {
			p.posts = append(p.posts, r.URL.Path)
		}
		to, _ := url.Parse(p.url)
		(&httputil.ReverseProxy{Rewrite: func(pr *httputil.ProxyRequest) { pr.SetURL(to) }}).ServeHTTP(w, r)
	}))
	t.Cleanup(func() { p.proxy.Close(); p.stop() })
	p.mustCadenza("login", p.proxy.URL)
	return p
}

// goAway stops the server.
func (p *proxied) goAway() { p.away = true; p.stop() }

// comeBack starts the server again with the same data, at another address.
func (p *proxied) comeBack() {
	p.t.Helper()
	cfg := p.cfg
	cfg.Addr = "127.0.0.1:0"
	next, err := app.New(context.Background(), cfg, "e2e", slog.New(slog.DiscardHandler))
	if err != nil {
		p.t.Fatal(err)
	}
	ts := httptest.NewServer(next.Handler())
	p.stop = sync.OnceFunc(func() { ts.Close(); next.Close() })
	p.url, p.away = ts.URL, false
}

// run runs the CLI; pause takes the place of each of its pauses.
func (p *proxied) run(pause func(), input string, args ...string) (string, int) {
	p.t.Helper()
	var out bytes.Buffer
	a := &cli.App{JSON: true, Stdin: strings.NewReader(input), Stdout: &out, Stderr: p.stderr, Getenv: func(k string) string { return p.env[k] },
		HTTP: http.DefaultClient, ConfigDir: filepath.Join(p.dir, "cfg"), Cwd: filepath.Join(p.dir, "work"), Home: filepath.Join(p.dir, "home"),
		Version: "0.1.0", Hostname: "vm-03", Sleep: func(context.Context, time.Duration) error { pause(); return nil }}
	code := a.Run(args)
	return out.String(), code
}

// While a server restarts, a proxy answers for it. A wait goes on and gets the
// answer given afterwards, from the CLI and over MCP; ask and the inbox say at
// once that the server is away, and asking again asks nothing twice.
func TestAgentsOutlastARestartBehindAProxy(t *testing.T) {
	p := startProxied(t)
	page := func(status int, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		}
	}
	question := func(text string) []string {
		return []string{"ask", text, "--waiting", "--why", "it matters", "--if-yes", "I go on", "--if-no", "I stop", "--title", text, "--new"}
	}
	for name, away := range map[string]http.HandlerFunc{
		"502": page(502, "<html>Bad gateway</html>"), "503": page(503, "busy"), "504": page(504, "<html>Timeout</html>"),
		"empty": page(200, ""), "sign-in page": page(200, "<html>Sign in</html>"), "404 page": page(404, "404 page not found"),
	} {
		t.Run(name, func(t *testing.T) {
			p.t, p.page = t, away
			for _, over := range []string{"cli", "mcp"} {
				id, _ := p.mustCadenza(question(name + " " + over)...)["question"].(string)
				pauses := 0
				restart := func() {
					if pauses++; pauses == 4 {
						p.comeBack()
						p.api("POST", "/api/v1/questions/"+id+"/answer", spec.AnswerInput{Text: "ship it"}, nil)
					}
				}
				p.onHold, p.posts = p.goAway, nil
				args, input := []string{"wait", id}, ""
				if over == "mcp" {
					args, input = []string{"mcp"}, mcpCall("wait", map[string]any{"question_id": id, "seconds": 45})
				}
				if out, code := p.run(restart, input, args...); code != 0 || !strings.Contains(out, "ship it") || pauses != 4 {
					t.Fatalf("%s: exit %d after %d pauses: %s %s", over, code, pauses, out, p.stderr.String())
				}
				if len(p.posts) != 1 {
					t.Errorf("%s: the answer was picked up with %v", over, p.posts)
				}
			}

			// These don't wait: they say so at once.
			never := func() { t.Error("a command that doesn't wait paused") }
			later := question(name + " later")
			p.goAway()
			for _, args := range [][]string{later, {"inbox"}} {
				if out, code := p.run(never, "", args...); code != spec.ExitUnreachable && code != spec.ExitError {
					t.Errorf("%s while the server is away: exit %d: %s", args[0], code, out)
				}
			}
			p.comeBack()
			first, again := p.mustCadenza(later...)["question"], p.mustCadenza(later...)["question"]
			if first == nil || first != again {
				t.Errorf("asked again: %v, then %v", first, again)
			}
		})
	}
}

// mcpCall is what a client writes to `cadenza mcp` to call one tool.
func mcpCall(tool string, args map[string]any) string {
	call, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": args}})
	return `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
` + string(call) + "\n"
}
