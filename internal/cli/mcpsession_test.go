package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// mcpClient starts `cadenza mcp` and connects to it as a client of this name,
// as a program that starts it over stdin and stdout does. end closes stdin
// and returns the exit code.
func (w *world) mcpClient(name string) (cs *mcp.ClientSession, end func() int) {
	w.t.Helper()
	fromClient, toServer := io.Pipe()
	fromServer, toClient := io.Pipe()
	a := w.app(toClient)
	a.Stdin = fromClient
	exit := make(chan int, 1)
	go func() { exit <- a.Run([]string{"mcp"}) }()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: name, Version: "1"}, nil).
		Connect(w.t.Context(), &mcp.IOTransport{Reader: fromServer, Writer: toServer}, nil)
	must(w.t, err)
	ended := false
	end = func() int {
		if ended {
			return 0
		}
		ended = true
		toServer.Close()
		code := <-exit
		toClient.Close()
		return code
	}
	w.t.Cleanup(func() { end() })
	return cs, end
}

func tool(t *testing.T, cs *mcp.ClientSession, name string, args any) string {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	must(t, err)
	text := res.Content[0].(*mcp.TextContent).Text
	if res.IsError {
		t.Fatalf("%s: %s", name, text)
	}
	return text
}

func (w *world) sessionKeys() int {
	files, _ := filepath.Glob(filepath.Join(w.dir, "config", "sessions", "*.key"))
	return len(files)
}

func firstArtifact(list string) string {
	_, rest, _ := strings.Cut(list, `"id":"`)
	id, _, _ := strings.Cut(rest, `"`)
	return id
}

// A client that sets no session id gets through every tool with nothing set:
// the running process is its session, under the client's name.
func TestAnMCPClientWithoutASessionGetsOneOfItsOwn(t *testing.T) {
	w := newWorld(t)
	w.login()
	delete(w.env, "CLAUDE_CODE_SESSION_ID")
	cs, end := w.mcpClient("Claude Desktop")
	tool(t, cs, "templates", nil)
	tool(t, cs, "inbox", nil)
	tool(t, cs, "ask", map[string]any{"text": "Ship?", "why": "ready", "if_yes": "I ship", "if_no": "I wait"})
	tool(t, cs, "post", map[string]any{"title": "Plan", "template": "note", "data": map[string]any{"body": "x"}})
	// One session made both, so it may go on in either.
	if got := tool(t, cs, "artifacts", nil); strings.Count(got, `"id":"t_`) != 2 {
		t.Errorf("the session's artifacts: %s", got)
	}
	view, err := w.Library.ThreadView(t.Context(), w.owner, firstArtifact(tool(t, cs, "artifacts", nil)))
	must(t, err)
	eq(t, "who made it", view.Thread.Agent, "claude-desktop")
	eq(t, "keys while it runs", w.sessionKeys(), 1)
	eq(t, "exit code", end(), 0)
	eq(t, "keys after it ended", w.sessionKeys(), 0)

	// The next start is a new session, which holds nothing of the last one.
	again, _ := w.mcpClient("Claude Desktop")
	if got := tool(t, again, "artifacts", nil); strings.Contains(got, `"id":"t_`) {
		t.Errorf("a new process continues the old session: %s", got)
	}
}

// A session the client does name wins, and its key stays for the next start.
func TestAnMCPClientKeepsTheSessionItNames(t *testing.T) {
	w := newWorld(t)
	w.login()
	delete(w.env, "CLAUDE_CODE_SESSION_ID")
	w.env["CADENZA_SESSION"], w.env["CADENZA_AGENT"] = "mine", "helper"
	for range 2 {
		cs, end := w.mcpClient("Claude Desktop")
		tool(t, cs, "post", map[string]any{"title": "Plan", "template": "note", "data": map[string]any{"body": "x"}})
		if got := tool(t, cs, "artifacts", nil); strings.Count(got, `"id":"t_`) != 1 {
			t.Errorf("not the same session: %s", got)
		}
		end()
		eq(t, "saved keys", w.sessionKeys(), 1)
	}
}

func TestAnMCPClientsNameAsAnAgent(t *testing.T) {
	for in, want := range map[string]string{
		"claude-code": "claude-code", "codex-mcp-client": "codex", "gemini-cli-mcp-client": "gemini", "cursor-vscode": "cursor",
		"opencode": "opencode", "Visual Studio Code": "visual-studio-code", "claude-ai": "claude-ai", "codexter": "codexter",
		"": "other", " / ": "other", "a\nb\x1b": "a-b", strings.Repeat("x", 40): strings.Repeat("x", 32),
	} {
		if got := clientAgent(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// Where a restart must go on in the same session, the help names the setting.
func TestMCPHelpSaysHowToKeepASession(t *testing.T) {
	a, stdout, _, _ := newHelpApp(t)
	a.Run([]string{"mcp", "--help"})
	for _, want := range []string{"needs no setting", "CADENZA_SESSION", "CADENZA_AGENT", "`env`"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("mcp --help lacks %q", want)
		}
	}
}

// The start page is written to a file as the template gives it, and never
// over another file.
func TestTemplatesStartWritesThePage(t *testing.T) {
	w := newWorld(t)
	w.login()
	out := w.mustRun("templates", "web-page", "--start", "page.html")
	page, err := os.ReadFile(filepath.Join(w.dir, "work", "page.html"))
	must(t, err)
	if got := string(page); out["file"] != "page.html" || !strings.HasPrefix(got, "<!doctype html>") || !strings.HasSuffix(got, "</html>\n") || !strings.Contains(got, "var(--cz-bg,") {
		t.Fatalf("said %v, wrote %.80q", out, got)
	}
	w.mustRun("post", "--title", "Page", "page.html")
	w.writeFile("page.html", []byte("my work"))
	for _, c := range []struct{ name, file, want string }{
		{"web-page", "page.html", "exists already"}, {"plan", "plan.html", "no page to start from"},
	} {
		w.stderr.Reset()
		if _, code := w.run("templates", c.name, "--start", c.file); code != 1 || !strings.Contains(w.stderr.String(), c.want) {
			t.Errorf("%s to %s: exit %d %s", c.name, c.file, code, w.stderr.String())
		}
	}
	if page, _ := os.ReadFile(filepath.Join(w.dir, "work", "page.html")); string(page) != "my work" {
		t.Errorf("wrote over the agent's file: %.40q", page)
	}
	if _, code := w.run("templates", "--start", "x.html"); code != 1 {
		t.Error("--start without a template")
	}
}
