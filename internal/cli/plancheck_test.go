package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// planCheck runs the hook as Claude Code does: the hook input on stdin.
func (w *world) planCheck(plan string, args ...string) (string, int) {
	w.t.Helper()
	in, _ := json.Marshal(map[string]any{"session_id": "sess-1", "tool_name": "ExitPlanMode", "tool_input": map[string]string{"plan": plan}})
	var out bytes.Buffer
	a := w.app(&out)
	a.Stdin = bytes.NewReader(in)
	w.stderr.Reset()
	code := a.Run(append([]string{"plan-check"}, args...))
	return out.String(), code
}

// pendingQuestion is the question the hook said it waits on.
func (w *world) pendingQuestion() string {
	w.t.Helper()
	m := regexp.MustCompile(`question (q_\w+)`).FindStringSubmatch(w.stderr.String())
	if m == nil {
		w.t.Fatalf("no question in %q", w.stderr.String())
	}
	return m[1]
}

func TestPlanCheckHoldsUntilApproved(t *testing.T) {
	w := newWorld(t)
	w.login()
	plan := "# Add GitHub sign-in\n\n1. OAuth app\n2. Callback"
	if _, code := w.planCheck(plan, "--timeout", "0"); code != spec.ExitPlanBlocked {
		t.Fatalf("no answer yet blocks: exit %d %s", code, w.stderr.String())
	}
	q := w.pendingQuestion()
	if _, code := w.planCheck(plan, "--timeout", "0"); code != spec.ExitPlanBlocked || w.pendingQuestion() != q {
		t.Fatal("the same plan again waits on the same review")
	}
	if _, err := w.Library.Answer(context.Background(), w.owner, q, library.AnswerInput{Verdict: spec.VerdictApprove}); err != nil {
		t.Fatal(err)
	}
	out, code := w.planCheck(plan, "--timeout", "0")
	if code != 0 || !strings.Contains(out, `"permissionDecision":"allow"`) {
		t.Fatalf("approved: exit %d %q %s", code, out, w.stderr.String())
	}
	threads, _ := w.Library.Inbox(context.Background(), w.owner, false)
	view, _ := w.Library.ThreadView(context.Background(), w.owner, threads.Threads[0].ID)
	if threads.Threads[0].Title != "Plan: Add GitHub sign-in" || len(view.Posts) != 1 || view.Posts[0].Attachments[0].Template != "plan" ||
		!strings.Contains(string(view.Posts[0].Attachments[0].Data), "Callback") {
		t.Fatalf("the plan is posted once, readable in the app: %+v", view.Posts)
	}
}

func TestPostReview(t *testing.T) {
	w := newWorld(t)
	w.login()
	m := w.mustRun("post", "--title", "Checkout", "--template", "progress", "--data", `{"summary":"halfway"}`, "--review")
	q, _ := m["question"].(string)
	if q == "" || !strings.Contains(m["next"].(string), "cadenza wait "+q) {
		t.Fatalf("post --review returns its review to wait on: %v", m)
	}
	plain := w.mustRun("post", "--title", "Checkout", "--template", "progress", "--data", `{"summary":"halfway"}`)
	if plain["question"] != nil || plain["next"] != nil || plain["post"] == m["post"] {
		t.Fatalf("the same post without --review is another call, asking nothing: %v", plain)
	}
}

func TestPlanSteps(t *testing.T) {
	steps := planSteps("Intro\n- one\n  2. two\n* three\nnot a step")
	if len(steps) != 3 || steps[1]["text"] != "two" {
		t.Fatalf("%+v", steps)
	}
	if steps := planSteps("just prose"); len(steps) != 1 {
		t.Fatalf("a plan without a list has one step: %+v", steps)
	}
	if firstLine("\n## Title here\nmore", 80) != "Title here" || firstLine("", 5) != "untitled" || firstLine("abcdefgh", 5) != "abcd…" {
		t.Fatal("firstLine")
	}
}

func TestPlanCheckPassesChangesToTheAgent(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.planCheck("Rewrite everything", "--timeout", "0")
	q := w.pendingQuestion()
	if _, err := w.Library.Answer(context.Background(), w.owner, q, library.AnswerInput{Verdict: spec.VerdictRequestChanges, Text: "Smaller steps"}); err != nil {
		t.Fatal(err)
	}
	if _, code := w.planCheck("Rewrite everything", "--timeout", "0"); code != spec.ExitPlanBlocked ||
		!strings.Contains(w.stderr.String(), "Smaller steps") {
		t.Fatalf("changes: exit %d %s", code, w.stderr.String())
	}
	if _, code := w.planCheck("", "--timeout", "0"); code != 0 {
		t.Fatal("no plan, nothing to check")
	}
}

func TestPlanCheckUnreachableIsANonBlockingError(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.srv.Close()
	if _, code := w.planCheck("A plan", "--timeout", "0"); code != spec.ExitUnreachable || !strings.Contains(w.stderr.String(), "unreachable") {
		t.Fatalf("exit %d %s", code, w.stderr.String())
	}
}

func TestSetupInstallsThePlanCheckHookOnce(t *testing.T) {
	w := newWorld(t)
	settings := filepath.Join(w.dir, "work", ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o700); err != nil {
		t.Fatal(err)
	}
	mine := `{"model":"opus","hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"lint.sh"}]}]}}`
	if err := os.WriteFile(settings, []byte(mine), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		w.mustRun("setup", "--agent", "claude-code", "--project", "--plan-check")
	}
	var got struct {
		Model string `json:"model"`
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Command string `json:"command"`
				Timeout int    `json:"timeout"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	b, _ := os.ReadFile(settings)
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	pre := got.Hooks["PreToolUse"]
	if got.Model != "opus" || len(pre) != 2 || pre[0].Hooks[0].Command != "lint.sh" || pre[1].Matcher != "ExitPlanMode" ||
		pre[1].Hooks[0].Command != planHookCommand || pre[1].Hooks[0].Timeout <= int(planCheckWait.Seconds()) {
		t.Fatalf("the user's settings stay and the hook is added once: %s", b)
	}
	w.mustRun("setup", "--agent", "claude-code", "--project", "--plan-check", "--remove")
	b, _ = os.ReadFile(settings)
	if strings.Contains(string(b), planHookCommand) || !strings.Contains(string(b), "lint.sh") {
		t.Fatalf("remove takes only the hook out: %s", b)
	}
	if _, code := w.run("setup", "--agent", "codex", "--plan-check"); code != spec.ExitError {
		t.Fatal("the hook is Claude Code's")
	}
}

func TestSetPlanHookOnAnEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if changed, err := setPlanHook(path, false); err != nil || changed {
		t.Fatalf("removing from nothing: %v %v", changed, err)
	}
	if changed, err := setPlanHook(path, true); err != nil || !changed {
		t.Fatalf("add: %v %v", changed, err)
	}
	if changed, _ := setPlanHook(path, false); !changed {
		t.Fatal("remove")
	}
	if b, _ := os.ReadFile(path); strings.TrimSpace(string(b)) != "{}" {
		t.Fatalf("empty again: %s", b)
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := setPlanHook(path, true); err == nil {
		t.Fatal("a broken file is left alone")
	}
}
