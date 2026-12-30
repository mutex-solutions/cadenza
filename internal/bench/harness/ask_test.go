package harness

import (
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// A question on its own is stored with a version that says why it is asked.
// Both go to one artifact in one transaction, so the artifact and the
// session are looked up, locked and checked once, not once for each.
func TestAQuestionOnItsOwnLooksItsArtifactUpOnce(t *testing.T) {
	for _, eng := range waitEngines(os.Getenv) {
		t.Run(eng.Name, func(t *testing.T) {
			ctx := t.Context()
			s, err := open(ctx, smallOptions(t), eng, "ask")
			if err != nil {
				t.Fatal(err)
			}
			defer s.close()
			s.env.Counter.StartTrace()
			err = serveDirect(ctx, s.env.Handler, s.w.ask(s.w.probe.key, s.w.askInput(s.w.fixtureFor(0).id)))
			calls := map[string]int{}
			for _, st := range s.env.Counter.EndTrace() {
				if words := strings.Fields(st.SQL); len(words) > 2 && words[1] == "name:" {
					calls[words[2]] += int(st.Count)
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			lock := 1
			if eng.Name == "sqlite" {
				lock = 0 // a transaction has the database for its writes
			}
			for name, want := range map[string]int{
				"LockThread": 0, "LockAndGetThread": lock, "GetThread": 1 - lock, "CountLiveSessions": 1, "GetPost": 0, // looked up
				"CreatePost": 1, "CreateQuestion": 1, "AppendEventForAll": 2, // stored
			} {
				if calls[name] != want {
					t.Errorf("%s ran %d times, want %d", name, calls[name], want)
				}
			}
		})
	}
}

// A CLI retry before pickup reads the question and answer without writing
// another decision. The same request after pickup starts a fresh artifact.
func TestAskRetryBeforePickupWritesNothing(t *testing.T) {
	for _, eng := range waitEngines(os.Getenv) {
		t.Run(eng.Name, func(t *testing.T) {
			ctx := t.Context()
			s, err := open(ctx, smallOptions(t), eng, "ask")
			if err != nil {
				t.Fatal(err)
			}
			defer s.close()
			in := s.w.askInput("")
			in.RetryID = "cli-quick-answer"
			ask := func() spec.AskOutput {
				t.Helper()
				var out spec.AskOutput
				if _, err := s.w.c.Do(ctx, s.w.ask(s.w.probe.key, in), &out); err != nil || out.QuestionID == "" {
					t.Fatalf("ask: %+v %v", out, err)
				}
				return out
			}
			first := ask()
			if err := serveDirect(ctx, s.env.Handler, s.w.answer(first.QuestionID, spec.AnswerInput{Choice: "a"})); err != nil {
				t.Fatal(err)
			}
			if got := ask(); got.QuestionID != first.QuestionID || got.ThreadID != first.ThreadID {
				t.Fatalf("before pickup: got %+v, want %+v", got, first)
			}
			acknowledge(ctx, t, s, "/api/v1/questions/"+first.QuestionID)
			if got := ask(); got.QuestionID == first.QuestionID || got.ThreadID == first.ThreadID {
				t.Fatalf("after pickup: reused %+v", got)
			}
		})
	}
}

func TestAskRetryAfterUpgradeKeepsTheLaterQuestion(t *testing.T) {
	for _, eng := range waitEngines(os.Getenv) {
		t.Run(eng.Name, func(t *testing.T) {
			ctx := t.Context()
			s, err := open(ctx, smallOptions(t), eng, "ask")
			if err != nil {
				t.Fatal(err)
			}
			defer s.close()
			in := s.w.askInput("")
			ask := func(id string) spec.AskOutput {
				t.Helper()
				in.RetryID = id
				var out spec.AskOutput
				if _, err := s.w.c.Do(ctx, s.w.ask(s.w.probe.key, in), &out); err != nil || out.QuestionID == "" {
					t.Fatalf("ask: %v", err)
				}
				return out
			}
			answer := func(q spec.AskOutput) {
				t.Helper()
				if err := serveDirect(ctx, s.env.Handler, s.w.answer(q.QuestionID, spec.AnswerInput{Choice: "a"})); err != nil {
					t.Fatal(err)
				}
			}
			const base = "cli-upgrade"
			first := ask(base)
			answer(first)
			// Older servers assigned this next retry id as soon as the first
			// question was answered, even before the agent picked up the answer.
			second := ask("ask:" + kernel.HashSecret(base + "\x00" + first.QuestionID)[:32])
			if second.QuestionID == first.QuestionID {
				t.Fatal("expected two questions")
			}
			check := func(stage string) {
				t.Helper()
				if got := ask(base); got.QuestionID != second.QuestionID || got.ThreadID != second.ThreadID {
					t.Fatalf("%s: returned first question: %t, want second question and thread", stage, got.QuestionID == first.QuestionID)
				}
			}
			check("second open")
			answer(second)
			check("both answers pending")
			acknowledge(ctx, t, s, "/api/v1/questions/"+first.QuestionID)
			check("first picked up")
		})
	}
}
