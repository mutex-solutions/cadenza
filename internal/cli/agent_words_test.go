package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// What an agent that knows only the guide types, and what it reads back.

// Global flags work before the command too: models often put them first.
func TestGlobalFlagsBeforeTheCommand(t *testing.T) {
	for in, want := range map[string]string{
		"--json status": "status --json",
		"--session s1 --agent-name aider post a.md":     "post --session s1 --agent-name aider a.md",
		"--server=http://x --json wait q_1 --timeout 5": "wait --server=http://x --json q_1 --timeout 5",
		"status --json":       "status --json",
		"post --title --json": "post --title --json",
		"--help":              "--help",
		"--nope status":       "--nope status",
		"--json":              "",
	} {
		if got := strings.Join(globalsLast(strings.Fields(in)), " "); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	f := newFakeAPI(t)
	f.answer("GET /api/v1/threads", spec.ThreadList{Threads: []spec.ThreadSummary{}})
	res := f.runText("--json", "artifacts")
	if res.code != 0 || !strings.HasPrefix(res.out.String(), `{"threads"`) || res.errOut.Len() != 0 {
		t.Fatalf("--json artifacts: exit %d %q %q", res.code, res.out.String(), res.errOut.String())
	}
	for _, args := range [][]string{{"--json", "help", "share"}, {"help", "--json", "share"}, {"--session", "s1", "help", "share"}} {
		a, stdout, stderr, _ := newHelpApp(t)
		if code := a.Run(args); code != 0 || !strings.Contains(stdout.String(), "--to-person VALUE") {
			t.Fatalf("%v: exit %d %s", args, code, stderr.String())
		}
	}
	if res = f.runText("--json", "artifacts", "--help"); res.code != 0 || !strings.Contains(res.out.String(), "cadenza artifacts") {
		t.Fatalf("--json artifacts --help: exit %d %q", res.code, res.out.String())
	}
}

// The command list shows a whole sentence, also one with "e.g." in it.
func TestCommandListKeepsASentenceWithAnExample(t *testing.T) {
	for in, want := range map[string]string{
		`Answer one comment, e.g. "fixed in round 2". More.`: `Answer one comment, e.g. "fixed in round 2".`,
		"List templates. With a name: one.":                  "List templates.",
		"No full stop":                                       "No full stop",
		"Ends with e.g. ":                                    "Ends with e.g. ",
	} {
		if got := firstSentence(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// Every flag in --help says what it does, and the notes hold what the guide
// has no room for.
func TestHelpExplainsEveryFlag(t *testing.T) {
	for _, c := range spec.Commands {
		for _, f := range append(c.CurrentFlags(), spec.GlobalFlags...) {
			if flagText(c.Name, f.Name) == "" {
				t.Errorf("cadenza %s --%s has no help text", c.Name, f.Name)
			}
		}
	}
	for command, flags := range commandFlagHelp {
		c, ok := spec.LookupCommand(command)
		if !ok {
			t.Errorf("help for a command that doesn't exist: %s", command)
			continue
		}
		for name := range flags {
			if !slices.ContainsFunc(c.CurrentFlags(), func(f spec.Flag) bool { return f.Name == name }) {
				t.Errorf("help for cadenza %s --%s, which it doesn't have", command, name)
			}
		}
	}
	for command := range commandNotes {
		if _, ok := spec.LookupCommand(command); !ok {
			t.Errorf("notes for a command that doesn't exist: %s", command)
		}
	}
	for command, wants := range map[string][]string{
		"ask":          {"--waiting ", "you are blocked", "--replaces VALUE", "read as yes/no", "--choice"},
		"post":         {"closes the open review", "uploaded as they are"},
		"add-template": {"name, use_for, guide, slots", "example", "cadenza templates plan --json"},
		"wait":         {"cadenza open <artifact id> --wait", "replaced_by"},
		"share":        {"pending", "cadenza hosts"},
		"status":       {"--agent-name <name>", "the same each time"},
		"inbox":        {"new session"},
	} {
		a, stdout, _, _ := newHelpApp(t)
		if code := a.Run([]string{command, "--help"}); code != 0 {
			t.Fatalf("%s --help: exit %d", command, code)
		}
		for _, want := range wants {
			if !strings.Contains(stdout.String(), want) {
				t.Errorf("%s --help lacks %q:\n%s", command, want, stdout.String())
			}
		}
	}
}

// wait can't take a request to read: it says what waits for one, before
// any call. A review replaced by a version that asks for none says so.
func TestWaitSaysWhatItCannotWaitFor(t *testing.T) {
	f := newFakeAPI(t)
	res := f.run("", "wait", "ar_abc")
	var refused map[string]string
	_ = json.Unmarshal(res.errOut.Bytes(), &refused)
	if res.code != spec.ExitError || !strings.Contains(refused["error"], "request to read") ||
		!strings.Contains(refused["fix"], "cadenza open <artifact id> --wait") || len(f.calls) != 0 {
		t.Fatalf("wait ar_…: exit %d %s (calls %v)", res.code, res.errOut.String(), f.calls)
	}
	f.answer("GET /api/v1/questions/q_1/wait", spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionReplaced, ReplacedBy: "p_2"})
	res = f.run("", "wait", "q_1", "--timeout", "0")
	var out map[string]string
	if err := json.Unmarshal(res.out.Bytes(), &out); err != nil || res.code != spec.ExitReplaced || out["replaced_by"] != "p_2" ||
		!strings.Contains(out["next"], "--review") || strings.Contains(out["next"], "no question is open") {
		t.Fatalf("replaced by a version: exit %d %s", res.code, res.out.String())
	}
	f.answer("GET /api/v1/questions/q_1/wait", spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionReplaced, ReplacedBy: "q_2"})
	if res = f.run("", "wait", "q_1", "--timeout", "0"); strings.Contains(res.out.String(), "next") {
		t.Fatalf("replaced by a question needs no hint: %s", res.out.String())
	}
}

// With --json everything on stderr is JSON, also the notice of a wait that
// goes on while the server is away.
func TestNoticeIsJSONWithJSON(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	calls := 0
	f.handle("GET /api/v1/questions/q_1/wait", func(w http.ResponseWriter, _ *http.Request) {
		if calls++; calls == 1 {
			writeFakeError(w, http.StatusServiceUnavailable, "unavailable", "server restarting", "")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered})
	})
	_, errOut, code := h.run("wait", "q_1", "--timeout", "60")
	var notice map[string]string
	if err := json.Unmarshal([]byte(errOut), &notice); err != nil || code != 0 || !strings.Contains(notice["notice"], "retrying") {
		t.Fatalf("stderr is not one JSON notice: exit %d %q (%v)", code, errOut, err)
	}
	text := f.runText("wait", "ar_1")
	if strings.HasPrefix(text.errOut.String(), "{") {
		t.Fatalf("without --json errors are for a person: %q", text.errOut.String())
	}
}

// done says which artifact it marked; a server before 0.3.5 says nothing,
// and the command still ends well.
func TestDonePrintsWhatItMarked(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("POST /api/v1/threads/latest/done", spec.DoneOutput{OK: true, ThreadID: "t_9", Title: "Checkout"})
	res := f.run("", "done", "--summary", "shipped")
	var out map[string]any
	if err := json.Unmarshal(res.out.Bytes(), &out); err != nil || res.code != 0 || out["thread"] != "t_9" || out["title"] != "Checkout" || out["ok"] != true {
		t.Fatalf("done: exit %d %s", res.code, res.out.String())
	}
	if text := f.runText("done"); !strings.Contains(text.out.String(), `Marked "Checkout" (t_9) ready for review`) {
		t.Fatalf("done for a person: %q", text.out.String())
	}
	f.answer("POST /api/v1/threads/latest/done", nil)
	if res = f.run("", "done"); res.code != 0 || strings.TrimSpace(res.out.String()) != `{"ok":true}` {
		t.Fatalf("done on an older server: exit %d %s", res.code, res.out.String())
	}
}

// The same post again returns the first one. When its question is closed the
// hint no longer says to wait for an answer.
func TestRepeatedPostHasNoStaleHint(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("POST /api/v1/posts", spec.ShowOutput{ThreadID: "t_1", PostID: "p_1", QuestionID: "q_1"})
	args := []string{"post", "--title", "Plan", "--template", "note", "--data", `{"body":"v1"}`, "--review"}
	res := f.run("", args...)
	if res.code != 0 || !strings.Contains(res.out.String(), "cadenza wait q_1") {
		t.Fatalf("first post: exit %d %s %s", res.code, res.out.String(), res.errOut.String())
	}
	f.answer("POST /api/v1/posts", spec.ShowOutput{ThreadID: "t_1", PostID: "p_1", QuestionID: "q_1", QuestionStatus: spec.QuestionAnswered})
	res = f.run("", args...)
	var out map[string]string
	if err := json.Unmarshal(res.out.Bytes(), &out); err != nil || strings.Contains(out["next"], "keep working") ||
		!strings.Contains(out["next"], "already answered: `cadenza wait q_1` prints the answer again") || !strings.Contains(out["next"], "--retry-id") {
		t.Fatalf("repeated post: %s", res.out.String())
	}
	if text := f.runText(args...).out.String(); strings.Contains(text, "is waiting for your human") || !strings.Contains(text, "Posted before") {
		t.Fatalf("repeated post, for a person: %s", text)
	}
	// Closed without an answer: nothing to fetch.
	for _, status := range []string{spec.QuestionDismissed, spec.QuestionReplaced} {
		next := postNext(spec.ShowOutput{QuestionID: "q_1", QuestionStatus: status})
		if !strings.Contains(next, "already "+status) || strings.Contains(next, "cadenza wait") || strings.Contains(next, "cadenza inbox") {
			t.Errorf("%s: %s", status, next)
		}
	}
}

// Secret-looking text in --data is hidden, and the agent is told, as for a file.
func TestTemplateDataWarnsWhenItHidesASecret(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("POST /api/v1/posts", spec.ShowOutput{ThreadID: "t_1", PostID: "p_1"})
	res := f.run("", "post", "--title", "Config", "--template", "note", "--data", `{"body":"password = \"hunter2-very-secret-9931\""}`)
	var out struct {
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal(res.out.Bytes(), &out); err != nil || res.code != 0 || len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], "--data: hid") {
		t.Fatalf("exit %d %s %s", res.code, res.out.String(), res.errOut.String())
	}
	var sent spec.ShowInput
	f.body("POST /api/v1/posts", &sent)
	if strings.Contains(string(sent.Attachments[0].Data), "hunter2") {
		t.Fatalf("the secret was sent: %s", sent.Attachments[0].Data)
	}
	res = f.run("", "post", "--title", "Plain", "--template", "note", "--data", `{"body":"nothing secret"}`)
	if strings.Contains(res.out.String(), "warnings") {
		t.Fatalf("a warning with nothing hidden: %s", res.out.String())
	}
}

// Text too long for one post is refused before anything is sent, in the
// agent's own terms: no template slot it never named, no advice to post the
// parts as versions, which replace each other.
func TestLongTextIsRefusedInTheAgentsTerms(t *testing.T) {
	f := newFakeAPI(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "big.md")
	if err := os.WriteFile(path, []byte(strings.Repeat("x ", 60000)), 0o600); err != nil {
		t.Fatal(err)
	}
	got := f.run("", "post", "--title", "Big", path)
	msg := got.errOut.String()
	if got.code != spec.ExitError || !strings.Contains(msg, "the text is 120000 characters") || strings.Contains(msg, "slot") ||
		strings.Contains(msg, "adds a version") || !strings.Contains(msg, "its own artifact") || f.called("POST /api/v1/posts") != 0 {
		t.Fatalf("exit %d %s", got.code, msg)
	}
}

// What the CLI can refuse by itself is refused before any file is sent.
func TestRefusedPostUploadsNothing(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("POST /api/v1/uploads", spec.UploadResponse{})
	dir := t.TempDir()
	file := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	log := file("small.log", "example log line")
	for want, args := range map[string][]string{
		"the text is 120000 characters": {file("big.md", strings.Repeat("x ", 60000)), log},
		"the summary is longer than":    {"--summary", strings.Repeat("s", spec.MaxSummary+1), log},
		"which needs a template":        {file("flow.mmd", "graph TD; a-->b"), log},
		"a template slot needs a file": {"--template", "ui-change", "--data",
			`{"summary":"x","after":{"file":"` + inJSON(file("after.md", "text")) + `"}}`, log},
	} {
		res := f.run("", append([]string{"post", "--title", "Big"}, args...)...)
		if res.code != spec.ExitError || !strings.Contains(res.errOut.String(), want) || f.called("POST /api/v1/uploads") != 0 {
			t.Errorf("%s: exit %d %s (calls %v)", want, res.code, res.errOut.String(), f.calls)
		}
	}
}

// A file's warning names the file once.
func TestFileWarningNamesTheFileOnce(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "r.html"), []byte(`<html><script src="https://x.example/a.js"></script></html>`), 0o600); err != nil {
		t.Fatal(err)
	}
	a := &App{Cwd: dir, Stderr: os.Stderr}
	_, warnings, cleanup, err := a.prepareFiles(t.Context(), nil, []string{"r.html"})
	defer cleanup()
	if err != nil || len(warnings) != 1 || strings.Count(warnings[0], "r.html") != 1 {
		t.Fatalf("warnings %q, %v", warnings, err)
	}
}

// A share that waits says how to get the answer; one that went out to
// somebody who has not accepted yet says there is nothing to wait for.
func TestShareSaysWhatComesNext(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("POST /api/v1/artifacts/t_1/share", spec.AgentShareOutput{Status: spec.ShareWaiting, RequestID: "pr_1"})
	res := f.run("", "share", "t_1", "--to-person", "@bao")
	if res.code != spec.ExitWaiting || !strings.Contains(res.out.String(), "cadenza wait pr_1") {
		t.Fatalf("waiting: exit %d %s %s", res.code, res.out.String(), res.errOut.String())
	}
	f.answer("POST /api/v1/artifacts/t_1/share", spec.AgentShareOutput{Status: spec.CopyPending})
	res = f.run("", "share", "t_1", "--to-person", "@bao")
	if res.code != 0 || !strings.Contains(res.out.String(), `"next":"sent;`) {
		t.Fatalf("pending: exit %d %s", res.code, res.out.String())
	}
	f.answer("POST /api/v1/artifacts/t_1/share", spec.AgentShareOutput{Status: spec.SharePublished, Link: "https://x.test/p/1"})
	if res = f.run("", "share", "t_1", "--to", "Home"); res.code != 0 || strings.Contains(res.out.String(), "next") {
		t.Fatalf("published: exit %d %s", res.code, res.out.String())
	}
}

// One template in JSON holds its guide and example once.
func TestTemplateJSONHasNoRepeats(t *testing.T) {
	f := newFakeAPI(t)
	def := json.RawMessage(`{"name":"standup","guide":"Fill did.","example":{"did":["x"]}}`)
	f.answer("GET /api/v1/templates/standup", spec.TemplateInfo{Name: "standup", Version: 2, Source: "agent", Definition: def,
		Guide: "Fill did.", Example: json.RawMessage(`{"did":["x"]}`)})
	res := f.run("", "templates", "standup")
	if res.code != 0 || strings.Count(res.out.String(), "Fill did.") != 1 || !strings.Contains(res.out.String(), `"version":2`) {
		t.Fatalf("exit %d %s", res.code, res.out.String())
	}
}

// status with no session id says what an agent must pass, not that it needs none.
func TestStatusWithoutASessionTellsAnAgentWhatToPass(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	delete(h.env, "CLAUDE_CODE_SESSION_ID")
	f.answer("GET /api/v1/version", spec.Version{Server: "0.3.5"})
	f.refuse("POST /api/v1/sessions", http.StatusBadRequest, "invalid", "no session named", "")
	out, errOut, code := h.run("status")
	if code != 0 || !strings.Contains(out, "--session <id> and --agent-name <name> with every command") {
		t.Fatalf("exit %d %s %s", code, out, errOut)
	}
}

// Without a session the refusal names both flags, the same each time, as the
// guide does: --session alone would make the agent "other".
func TestNoSessionRefusalNamesBothFlags(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	delete(h.env, "CLAUDE_CODE_SESSION_ID")
	for _, opencode := range []string{"", "1"} {
		h.env[opencodeEnv] = opencode
		_, errOut, code := h.run("inbox")
		if code == 0 || !strings.Contains(errOut, "--session") || !strings.Contains(errOut, "--agent-name") {
			t.Errorf("OpenCode %q: exit %d %s", opencode, code, errOut)
		}
	}
}

// done over the local MCP server names the artifact too.
func TestLocalMCPDoneSaysWhatItMarked(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	f.answer("POST /api/v1/threads/latest/done", spec.DoneOutput{OK: true, ThreadID: "t_9", Title: "Checkout"})
	b := &localBackend{a: h.app(io.Discard, io.Discard), f: &flags{}}
	out, err := b.Done(t.Context(), "", "")
	raw, _ := json.Marshal(out)
	if err != nil || !strings.Contains(string(raw), `"t_9"`) || !strings.Contains(string(raw), "Checkout") {
		t.Fatalf("done %s, %v", raw, err)
	}
}

// The JSON notice goes out like every other JSON line: a control character a
// server put in its words reaches the terminal only as an escape.
func TestNoticeEscapesControlCharacters(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	calls := 0
	f.handle("GET /api/v1/questions/q_1/wait", func(w http.ResponseWriter, _ *http.Request) {
		if calls++; calls == 1 {
			writeFakeError(w, http.StatusServiceUnavailable, "unavailable", "restarting \u009b2J", "")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered})
	})
	_, errOut, code := h.run("wait", "q_1", "--timeout", "60")
	var notice map[string]string
	if err := json.Unmarshal([]byte(errOut), &notice); err != nil || code != 0 || !strings.Contains(notice["notice"], "\u009b") {
		t.Fatalf("stderr is not one JSON notice with the server's words: exit %d %q (%v)", code, errOut, err)
	}
	if strings.ContainsRune(errOut, '\u009b') {
		t.Fatalf("a control character reached the terminal: %q", errOut)
	}
}
