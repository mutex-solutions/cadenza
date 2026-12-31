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

	"github.com/mutex-solutions/cadenza/internal/media"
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
	goal, steps := planParts("Intro\n- one\n  2. two\n* three\nnot a step")
	if len(steps) != 3 || steps[1]["text"] != "two" || goal != "Intro\nnot a step" {
		t.Fatalf("%q %+v", goal, steps)
	}
	if goal, steps := planParts("just prose"); len(steps) != 1 || goal != "just prose" {
		t.Fatalf("a plan without a list has one step: %q %+v", goal, steps)
	}
	if firstLine("\n## Title here\nmore", 80) != "Title here" || firstLine("", 5) != "untitled" || firstLine("abcdefgh", 5) != "abcd…" ||
		firstLine("abc🇻🇳🇻🇳", 5) != "abc…" {
		t.Fatal("firstLine")
	}
}

// A plan headed "# Plan: …" is titled once, and its steps show once,
// as the checklist, not again in the goal.
func TestPlanSaysEverythingOnce(t *testing.T) {
	plan := "# Plan: add CSV export\n\n1. Add an export endpoint.\n2. Add a button in Settings.\n\nRisks: large accounts."
	if got := planTitle(plan); got != "Plan: add CSV export" {
		t.Fatalf("title %q", got)
	}
	if got := planTitle("# Add GitHub sign-in"); got != "Plan: Add GitHub sign-in" {
		t.Fatalf("title %q", got)
	}
	goal, steps := planParts(plan)
	if goal != "Risks: large accounts." || len(steps) != 2 || steps[0]["text"] != "Add an export endpoint." {
		t.Fatalf("goal %q steps %+v", goal, steps)
	}
	if goal, _ := planParts("# Only a title\n- one"); goal != "Only a title" {
		t.Fatalf("a plan of a title and steps keeps the title as its goal: %q", goal)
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

// Changes asked for on one part of the plan name that part.
func TestPlanCheckSaysWhichPartToChange(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.planCheck("Rewrite everything", "--timeout", "0")
	in := library.AnswerInput{Verdict: spec.VerdictRequestChanges, Text: "Smaller steps", Spot: &library.Spot{Block: "steps"}}
	if _, err := w.Library.Answer(context.Background(), w.owner, w.pendingQuestion(), in); err != nil {
		t.Fatal(err)
	}
	if _, code := w.planCheck("Rewrite everything", "--timeout", "0"); code != spec.ExitPlanBlocked ||
		!strings.Contains(w.stderr.String(), `(about "steps" of version 1) Smaller steps`) {
		t.Fatalf("changes: exit %d %s", code, w.stderr.String())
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

// Removing the guide takes the hook with it, without --plan-check.
func TestSetupRemoveTakesThePlanCheckHook(t *testing.T) {
	w := newWorld(t)
	settings := filepath.Join(w.dir, "work", ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o700); err != nil {
		t.Fatal(err)
	}
	mine := `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"lint.sh"}]}]}}`
	if err := os.WriteFile(settings, []byte(mine), 0o600); err != nil {
		t.Fatal(err)
	}
	w.mustRun("setup", "--agent", "claude-code", "--project", "--plan-check")
	w.mustRun("setup", "--agent", "codex", "--project", "--remove")
	b, _ := os.ReadFile(settings)
	if !strings.Contains(string(b), planHookCommand) {
		t.Fatalf("removing Codex leaves Claude Code's hook: %s", b)
	}
	if out := w.mustRun("setup", "--project", "--remove"); out["plan_check"] != settings {
		t.Fatalf("remove does not say it took the hook out: %v", out)
	}
	if b, _ = os.ReadFile(settings); strings.Contains(string(b), planHookCommand) || !strings.Contains(string(b), "lint.sh") {
		t.Fatalf("remove without --plan-check left the hook: %s", b)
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

// The plan check takes the answer from the inbox, so it is the only one that
// can say that files came with it, and that they are no orders.
func TestPlanCheckSaysThatFilesCame(t *testing.T) {
	for verdict, exit := range map[string]int{spec.VerdictRequestChanges: spec.ExitPlanBlocked, spec.VerdictApprove: 0} {
		w := newWorld(t)
		w.login()
		w.planCheck("Rewrite everything", "--timeout", "0")
		file := w.Upload("sketch.txt", media.TypeOctetStream, []byte("a sketch"))
		in := library.AnswerInput{Verdict: verdict, Text: "like the file", Files: []media.FileRef{file}}
		if _, err := w.Library.Answer(context.Background(), w.owner, w.pendingQuestion(), in); err != nil {
			t.Fatal(err)
		}
		out, code := w.planCheck("Rewrite everything", "--timeout", "0")
		if said := out + w.stderr.String(); code != exit || !strings.Contains(said, "sketch.txt") || !strings.Contains(said, media.FilesStep(1)) {
			t.Errorf("%s: exit %d, Claude Code hears only: %s", verdict, code, said)
		}
	}
}

// Comments sent with the verdict stay in the inbox, and Claude Code is told to
// look there, once.
func TestPlanCheckTellsOfCommentsSentWithIt(t *testing.T) {
	for verdict, exit := range map[string]int{spec.VerdictRequestChanges: spec.ExitPlanBlocked, spec.VerdictApprove: 0} {
		w := newWorld(t)
		w.login()
		w.planCheck("Rewrite everything", "--timeout", "0")
		question := w.pendingQuestion()
		thread := w.mustRun("artifacts")["threads"].([]any)[0].(map[string]any)["id"].(string)
		view, err := w.Library.ThreadView(t.Context(), w.owner, thread)
		must(t, err)
		post := view.Posts[0].ID
		file := w.Upload("sketch.txt", media.TypeOctetStream, []byte("a sketch"))
		_, err = w.Library.SendAnswers(t.Context(), w.owner, thread, library.SendAnswersInput{SendID: "send-0001",
			Review:   &library.QueuedReview{QuestionID: question, Verdict: verdict, Text: "mind the notes", PostID: post, Files: []media.FileRef{file}},
			Comments: []library.QueuedComment{{PostID: post, Kind: spec.ReplyNote, Text: "one"}, {PostID: post, Kind: spec.ReplyNote, Text: "two"}}})
		must(t, err)
		out, code := w.planCheck("Rewrite everything", "--timeout", "0")
		said := out + w.stderr.String()
		if code != exit || strings.Count(said, "There are 2 comments: run `cadenza inbox`.") != 1 || strings.Count(said, media.FilesStep(1)) != 1 {
			t.Errorf("%s: exit %d, Claude Code hears only: %s", verdict, code, said)
		}
		if inbox, _ := w.run("inbox"); !strings.Contains(inbox, `"one"`) || !strings.Contains(inbox, `"two"`) || strings.Contains(inbox, "mind the notes") {
			t.Errorf("%s: the inbox gives %s", verdict, inbox)
		}
	}
}
