package harness

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/bench/budget"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestFullTierTimesAnswersAndAccess(t *testing.T) {
	seen := map[string]bool{}
	for _, a := range FullOptions().selected() {
		seen[a.Endpoint] = true
		for _, engine := range []string{"sqlite", "postgres"} {
			b, ok := budget.For(engine, a.Name)
			if !ok || b.P50 <= 0 || b.P50 > b.P95 || b.P95 > b.P99 {
				t.Error(engine, a.Name, b)
			}
		}
	}
	t.Logf("spec=%d actions=%d timed endpoints=%d", len(spec.Endpoints), len(Actions()), len(seen))
	for _, name := range []string{"send-answers", "post-answers", "access-request-wait", "withdraw", "reply-take-back", "session-end"} {
		if !seen[name] {
			t.Errorf("%s: no action in full tier", name)
		}
	}
}

func TestFirstShareSamplesCoverTheTail(t *testing.T) {
	o := FullOptions()
	a, ok := byName("first-share")
	if !ok {
		t.Fatal("no first-share")
	}
	if n := a.samples(o.Samples); n < o.MinSamplesP99 {
		t.Errorf("first-share: %d timed calls in full tier, need at least %d for p99 under load", n, o.MinSamplesP99)
	}
}

func TestOnlyRejectsUnknownActions(t *testing.T) {
	for _, only := range [][]string{{"absent"}, {"post", "absent"}} {
		_, err := Run(t.Context(), Options{Only: only})
		if err == nil || !strings.Contains(err.Error(), "absent") {
			t.Errorf("only %v: want unknown action error before startup, got %v", only, err)
		}
	}
}

func TestUnsentClearsExistingMarks(t *testing.T) {
	a, _ := byName("artifact-unsent")
	w := &World{}
	for i := range fixtureThreads {
		w.fixtures = append(w.fixtures, fixture{id: fmt.Sprint(i)})
	}
	marks := map[string]bool{}
	cleared := 0
	for i := range warmCalls + QuickOptions().Samples {
		c := a.Call(w, i)
		mark := c.Body.(spec.UnsentInput).Unsent
		if !mark && marks[c.Path] && i >= warmCalls {
			cleared++
		}
		marks[c.Path] = mark
	}
	if cleared != 100 {
		t.Errorf("%d of 100 measured clears removed a mark", cleared)
	}
}

func TestProbesMeasureReadyResults(t *testing.T) {
	o := smallOptions(t)
	ctx := t.Context()
	s, err := open(ctx, o, o.Engines[0], "ready")
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	for _, name := range []string{"inbox", "files", "send-answers", "post-answers", "access-request-wait"} {
		t.Run(name, func(t *testing.T) {
			a, ok := byName(name)
			if !ok {
				t.Fatal("missing probe")
			}
			if err := setUp(ctx, s.w, a, warmCalls+1); err != nil {
				t.Fatal(err)
			}
			call := a.Call(s.w, warmCalls)
			read := func(out any) {
				t.Helper()
				if _, err := s.w.c.Do(ctx, call, out); err != nil {
					t.Fatal(err)
				}
			}
			checkReady(t, name, read)
		})
	}
}

func checkReady(t *testing.T, name string, read func(any)) {
	t.Helper()
	switch name {
	case "files":
		var out spec.ReplyFiles
		read(&out)
		if len(out.Files) != 1 || out.Files[0].URL == "" {
			t.Fatalf("files probe returned %d files, want a signed link", len(out.Files))
		}
	case "inbox":
		var out spec.ResponsesOutput
		read(&out)
		if len(out.Items) != 1 {
			t.Fatalf("inbox has %d pending replies, want one", len(out.Items))
		}
	case "send-answers":
		var out spec.SendAnswersOutput
		read(&out)
		if len(out.Replies) != 2 || out.Replayed {
			t.Errorf("did not send two fresh answers: %+v", out)
		}
	case "post-answers":
		var out spec.PostAnswers
		read(&out)
		if out.Open != 0 || !bothAnswered(out.Items) {
			t.Errorf("answers not ready: %+v", out)
		}
	case "access-request-wait":
		var out spec.OpenRequestOutput
		read(&out)
		if out.Status != spec.OpenEditable {
			t.Errorf("request not decided: %+v", out)
		}
	}
}

func TestFirstShareRunsWithinEachOwnersLimit(t *testing.T) {
	o := smallOptions(t)
	o.Only = []string{"first-share"}
	o.Samples, o.ProfileCalls = 100, 50
	ctx := t.Context()
	s, err := open(ctx, o, o.Engines[0], "main")
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	a, _ := byName("first-share")
	if _, err := profile(ctx, s.env, s.w, a, o.ProfileCalls); err != nil {
		t.Fatal(err)
	}
	var out spec.FirstShare
	if _, err := s.w.c.Do(ctx, a.Call(s.w, 0), &out); err != nil || out.Versions != 30 {
		t.Fatalf("first-share has %d versions: %v", out.Versions, err)
	}
	r := probe(ctx, s.w, a, o.Samples)
	if r.Latency.N != 100 || r.Errors != 0 {
		t.Fatalf("first-share: %d successes, %d errors: %s %s", r.Latency.N, r.Errors, r.FirstError, r.SetupError)
	}
}

func bothAnswered(items []spec.PostAnswer) bool {
	return len(items) == 2 && items[0].Answer != nil && items[1].Answer != nil
}
