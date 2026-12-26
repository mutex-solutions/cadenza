package library

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// numberingRepo is a Repo that only appends events; the rest is never called.
type numberingRepo struct {
	Repo
	next int64
}

func (r *numberingRepo) AppendEvent(_ context.Context, e *eventlogdomain.Event) error {
	r.next++
	e.Seq = r.next
	return nil
}

func (r *numberingRepo) AppendEventForAll(ctx context.Context, e, _ eventlogdomain.Event) ([]eventlogdomain.Event, error) {
	err := r.AppendEvent(ctx, &e)
	return []eventlogdomain.Event{e}, err
}

// passStore runs fn directly, as a transaction that always commits.
type passStore struct {
	Repo
	Pages
	repo *numberingRepo
}

func (s passStore) InTx(_ context.Context, fn func(Repo) error) error { return fn(s.repo) }

// A panic inside a transaction must not leave its batch open: the bus would
// hold every later event behind it.
func TestTxPanicLeavesNoOpenBatch(t *testing.T) {
	bus := eventlog.NewBus(0)
	s := &Service{store: passStore{repo: &numberingRepo{}}, pub: bus}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("the panic should reach the caller")
			}
		}()
		_ = s.tx(context.Background(), func(_ Repo, rec *recorder) error {
			if _, err := rec.add(context.Background(), eventlogdomain.Event{Owner: "o"}); err != nil {
				return err
			}
			panic("boom")
		})
	}()
	if bus.OpenBatches() != 0 {
		t.Fatal("the batch is still open after a panic")
	}
	if err := s.tx(context.Background(), func(_ Repo, rec *recorder) error {
		_, err := rec.add(context.Background(), eventlogdomain.Event{Owner: "o"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if bus.Released() != 2 {
		t.Fatalf("later event held: released %d", bus.Released())
	}
}
