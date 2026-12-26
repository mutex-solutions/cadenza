package cli

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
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

func TestLocalMCPAdvertisesAFixedToolList(t *testing.T) {
	cs, _ := newWorld(t).mcpClient("test")
	if tools := cs.InitializeResult().Capabilities.Tools; tools == nil || tools.ListChanged {
		t.Errorf("want a fixed tool list, got %+v", tools)
	}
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

// noOwnSession starts a world whose MCP clients name no session.
func noOwnSession(t *testing.T) *world {
	w := newWorld(t)
	w.login()
	delete(w.env, "CLAUDE_CODE_SESSION_ID")
	return w
}

// Once its program ended, nobody can hear the session: the owner's answer is
// refused, so that they choose another agent, and their words stay.
func TestAnEndedMCPClientGetsNoAnswers(t *testing.T) {
	w := noOwnSession(t)
	cs, end := w.mcpClient("Claude Desktop")
	var ask spec.AskOutput
	must(t, json.Unmarshal([]byte(tool(t, cs, "ask", map[string]any{"text": "Ship?", "why": "ready", "if_yes": "I ship", "if_no": "I wait"})), &ask))
	eq(t, "exit code", end(), 0)
	if _, err := w.Library.Answer(t.Context(), w.owner, ask.QuestionID, library.AnswerInput{Text: "yes"}); !kernel.Is(err, kernel.KindConflict) {
		t.Errorf("an answer nobody can pick up: %v", err)
	}
	if view, err := w.Library.ThreadView(t.Context(), w.owner, ask.ThreadID); err != nil || view.Questions[0].Status != "open" {
		t.Errorf("the question stays open for another agent: %+v, %v", view.Questions, err)
	}
	// It is the running program's session only: one the client names goes on.
	w.env["CADENZA_SESSION"] = "mine"
	cs, end = w.mcpClient("Claude Desktop")
	must(t, json.Unmarshal([]byte(tool(t, cs, "ask", map[string]any{"text": "Ship?", "why": "ready", "if_yes": "I ship", "if_no": "I wait"})), &ask))
	end()
	_, err := w.Library.Answer(t.Context(), w.owner, ask.QuestionID, library.AnswerInput{Text: "yes"})
	must(t, err)
}

// What the client's session left on the computer goes with it: its lock too,
// and also when the default pairing changed or the server can't end it.
func TestAnEndedMCPClientLeavesNoFiles(t *testing.T) {
	for name, meanwhile := range map[string]func(w *world){
		"plain": func(*world) {},
		"another default server": func(w *world) {
			must(t, w.app(io.Discard).saveConfig(&Config{Server: "https://example.invalid", MachineID: "b", MachineName: "b"}, "fake"))
		},
		"server away": func(w *world) { w.srv.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			w := noOwnSession(t)
			cs, end := w.mcpClient("Claude Desktop")
			tool(t, cs, "templates", nil)
			eq(t, "keys while it runs", w.sessionKeys(), 1)
			meanwhile(w)
			eq(t, "exit code", end(), 0)
			eq(t, "keys", w.sessionKeys(), 0)
			locks, err := filepath.Glob(filepath.Join(w.dir, "config", "locks", "*.key.lock"))
			must(t, err)
			eq(t, "locks", len(locks), 0)
		})
	}
}

// An older server has no way to end a session; that is no error.
func TestAnOlderServerCannotEndASession(t *testing.T) {
	w, f := noOwnSession(t), newFakeAPI(t)
	must(t, w.app(io.Discard).saveConfig(&Config{Server: f.srv.URL, MachineName: "vm-03"}, "machine-key"))
	f.answer("POST /api/v1/sessions", map[string]string{"session_key": "session-key"})
	f.answer("GET /api/v1/templates", spec.TemplateList{})
	cs, end := w.mcpClient("Claude Desktop")
	tool(t, cs, "templates", nil)
	w.stderr.Reset()
	eq(t, "exit code", end(), 0)
	eq(t, "asked to end it", f.called("DELETE /api/v1/session"), 1)
	eq(t, "said", w.stderr.String(), "")
	eq(t, "keys", w.sessionKeys(), 0)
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

// The command it gives posts the file, whatever its name.
func TestTemplatesStartNamesAPostThatWorks(t *testing.T) {
	w := newWorld(t)
	w.login()
	for file, want := range map[string]string{
		"page.html": " -- page.html`", "trang của tôi.html": " -- 'trang của tôi.html'`", "it's.html": ` -- 'it'\''s.html'` + "`", "-page.html": " -- -page.html`",
	} {
		out := w.mustRun("templates", "web-page", "--start="+file)
		if next, _ := out["next"].(string); !strings.HasSuffix(next, want) {
			t.Errorf("%s: %s", file, next)
		}
		w.mustRun("post", "--title", "Page", "--", file)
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
	for _, args := range [][]string{{"--start", "x.html"}, {"--start="}, {"web-page", "--start="}, {"web-page", "--start", " "}} {
		if out, code := w.run(append([]string{"templates"}, args...)...); code != 1 || out != "" {
			t.Errorf("%q: exit %d, %.80q", args, code, out)
		}
	}
}
