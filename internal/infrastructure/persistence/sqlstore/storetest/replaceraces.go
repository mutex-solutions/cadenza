package storetest

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// anyTemplate is library.Templates that accepts whatever a post fills in.
type anyTemplate struct{}

func (anyTemplate) Check(_ context.Context, _ kernel.OwnerID, _ string, _ int, data json.RawMessage) (library.Checked, error) {
	return library.Checked{Version: 1, View: data}, nil
}

// testReplaceVsAnswer: an agent replaces a question, with new reasons that
// get a version of their own, while the owner answers it. One of the two
// wins, and the version is there only when the replacement did.
func testReplaceVsAnswer(t *testing.T, s Store) {
	lib := library.NewService(library.Deps{Store: s.Library(), Files: storedFiles{}, Renderer: plainText{}, Templates: anyTemplate{},
		Clock: kernel.NewFakeClock(t0), Publisher: eventlog.NewBus(0)})
	works := make([]agentWork, racePairs)
	for i := range works {
		works[i] = newAgentWork(t, s, fmt.Sprintf("Plan %d", i), false)
	}
	asks, answers := make([]error, racePairs), make([]error, racePairs)
	raceSides(func(p int) {
		_, asks[p] = lib.Ask(ctx, works[p].a, library.AskInput{Text: "better?", Why: "news", IfYes: "go", IfNo: "stop",
			Replaces: works[p].open, RetryID: "q2"})
	}, func(p int) {
		_, answers[p] = lib.Answer(ctx, owner, works[p].open, library.AnswerInput{Text: "yes"})
	})
	for p, w := range works {
		if (asks[p] == nil) == (answers[p] == nil) || !kernel.Is(orNil(asks[p], answers[p]), kernel.KindConflict) {
			t.Fatalf("pair %d: replace %v, answer %v; want one to win and one conflict", p, asks[p], answers[p])
		}
		want := 1
		if asks[p] == nil {
			want = 2
		}
		if posts, err := s.Library().ListPosts(ctx, owner, w.thread); err != nil || len(posts) != want {
			t.Fatalf("pair %d: %d versions %v, want %d (replace %v)", p, len(posts), err, want, asks[p])
		}
	}

	w := newAgentWork(t, s, "Late answer", false)
	store := &meanwhile{Store: s.Library(), on: "thread", change: func(r library.Repo) error {
		q, err := r.GetQuestion(ctx, owner, w.open)
		if err != nil {
			return err
		}
		if err := q.Answer("", "yes", t0); err != nil {
			return err
		}
		return r.CloseQuestion(ctx, q)
	}}
	late := library.NewService(library.Deps{Store: store, Files: storedFiles{}, Renderer: plainText{}, Templates: anyTemplate{},
		Clock: kernel.NewFakeClock(t0), Publisher: eventlog.NewBus(0)})
	_, err := late.Ask(ctx, w.a, library.AskInput{Text: "better?", Why: "news", IfYes: "go", IfNo: "stop", Replaces: w.open, RetryID: "q2"})
	if !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("answered before the thread was locked: %v, want a conflict", err)
	}
	if posts, err := s.Library().ListPosts(ctx, owner, w.thread); err != nil || len(posts) != 1 {
		t.Fatalf("the refused ask left %d versions %v", len(posts), err)
	}
}
