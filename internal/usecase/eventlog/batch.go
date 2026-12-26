package eventlog

import (
	"container/heap"
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

// Appender stores an event and sets its Seq. A context's transaction Repo
// implements it.
type Appender interface {
	AppendEvent(ctx context.Context, e *eventlogdomain.Event) error
	// AppendEventForAll stores e, an event of an artifact's owner, and in the
	// same statement member once for each other person who can open the
	// artifact now. It returns what it stored: e first, then theirs by Seq.
	AppendEventForAll(ctx context.Context, e, member eventlogdomain.Event) ([]eventlogdomain.Event, error)
}

// Batch carries one transaction's events to the bus. Make one per
// transaction, append through it, then call Commit after the transaction
// commits or Abort after it fails. Defer Abort right away: it is a no-op once
// the batch is closed, and a batch left open holds back every later event.
// A Batch is used by one goroutine.
type Batch struct {
	bus      *Bus
	floor    int64
	openedAt time.Time
	opened   bool
	closed   bool
	warned   bool // a stall was logged
	events   []eventlogdomain.Event
}

// Batch starts a batch. Nothing is held back until its first Append.
func (b *Bus) Batch() *Batch { return &Batch{bus: b} }

// Append stores e through to and remembers it for Commit. Other people who can
// open e's artifact get a row of their own beside it
// (eventlogdomain.Event.ForMembers); it is done here, so that no change can
// forget them. The batch opens on
// the first call, before storage numbers the event, which is what lets the
// bus tell a number that may still commit from one that never will.
func (t *Batch) Append(ctx context.Context, to Appender, e eventlogdomain.Event) (eventlogdomain.Event, error) {
	if !t.opened {
		t.bus.register(t)
		t.opened = true
	}
	if member, ok := e.ForMembers(); ok {
		all, err := to.AppendEventForAll(ctx, e, member)
		if err != nil {
			return e, err
		}
		for _, event := range all {
			tracework.Published(ctx, event.Seq)
		}
		t.events = append(t.events, all...)
		return all[0], nil
	}
	if err := to.AppendEvent(ctx, &e); err != nil {
		return e, err
	}
	tracework.Published(ctx, e.Seq)
	t.events = append(t.events, e)
	return e, nil
}

// Commit hands the batch's events to the bus once its transaction has
// committed. Events are delivered as soon as no earlier number can still
// commit.
func (t *Batch) Commit() { t.close(t.events) }

// Abort closes the batch without events, after its transaction failed.
func (t *Batch) Abort() { t.close(nil) }

func (t *Batch) close(events []eventlogdomain.Event) {
	if !t.opened || t.closed {
		return
	}
	t.closed = true
	b := t.bus
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.open, t)
	for _, e := range events {
		heap.Push(&b.held, e)
		b.reported = max(b.reported, e.Seq)
	}
	b.release()
	b.warnStalled()
}

// register registers t as open. Its floor is the highest number reported so
// far, which is at most the highest committed: a safe, conservative bound.
func (b *Bus) register(t *Batch) {
	b.mu.Lock()
	t.floor, t.openedAt = b.reported, b.clock.Now()
	b.open[t] = struct{}{}
	b.mu.Unlock()
}

// InTx runs fn in a transaction through inTx, appending through t, then
// commits t if the transaction committed and aborts it otherwise (also when fn
// panics). When fn succeeded but the commit itself failed, the outcome is
// unknown, so t is committed anyway: a change that did not happen only makes
// readers look again, while one that did happen and is never released would
// be skipped.
func InTx[R any](ctx context.Context, t *Batch, inTx func(context.Context, func(R) error) error, fn func(R) error) error {
	defer t.Abort()
	ran := false
	err := inTx(ctx, func(r R) error {
		if err := fn(r); err != nil {
			return err
		}
		ran = true
		return nil
	})
	if err == nil || ran {
		t.Commit()
	}
	return err
}
