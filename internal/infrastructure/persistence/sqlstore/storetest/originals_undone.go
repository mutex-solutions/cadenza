package storetest

import (
	"context"
	"errors"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// An action that fails after its line was written leaves neither.
func testOriginalTraceUndone(t *testing.T, s Store) {
	w := newAgentWork(t, s, "Plan", false)
	lib := libraryOver(failingStore{s.Library()})
	before := len(traceOf(t, s, w.thread))
	for name, act := range map[string]func() error{
		"a dismiss": func() error { return lib.Dismiss(ctx, owner, w.open) },
		"an answer": func() error {
			_, err := lib.Answer(ctx, owner, w.open, library.AnswerInput{Text: "yes"})
			return err
		},
		"archiving": func() error {
			return lib.SetThreadStatus(ctx, owner, w.thread, library.ThreadStatusInput{Status: librarydomain.ThreadArchived})
		},
		"a delete": func() error { return lib.Delete(ctx, owner, w.thread) },
	} {
		if err := act(); !errors.Is(err, errAfterLine) {
			t.Errorf("%s: %v, want it to fail after its line", name, err)
		}
		th, err := s.Library().GetThread(ctx, owner, w.thread)
		must(t, err)
		q, err := s.Library().GetQuestion(ctx, owner, w.open)
		must(t, err)
		if th.Archived() || !q.Open() {
			t.Errorf("%s failed and stays: %+v, question %q", name, th, q.Status)
		}
		if _, err := s.Library().AnswerFor(ctx, owner, w.open); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%s failed and left an answer: %v", name, err)
		}
		if lines := traceOf(t, s, w.thread); len(lines) != before {
			t.Errorf("%s failed and left a line: %+v", name, lines)
		}
	}
}

var errAfterLine = errors.New("failed after the line")

// failingStore writes each line of the trace, then fails the transaction.
type failingStore struct{ library.Store }

func (f failingStore) InTx(c context.Context, fn func(library.Repo) error) error {
	return f.Store.InTx(c, func(r library.Repo) error { return fn(failingRepo{r}) })
}

type failingRepo struct{ library.Repo }

func (r failingRepo) AddTrace(c context.Context, l library.TraceLine) error {
	return errors.Join(r.Repo.AddTrace(c, l), errAfterLine)
}
