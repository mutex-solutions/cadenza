package eventlog

import (
	"context"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
)

// fakeLog numbers events in increasing order, like storage, and keeps the
// committed ones for readers catching up.
type fakeLog struct {
	next      atomic.Int64
	mu        sync.Mutex
	committed map[int64]bool
}

func (l *fakeLog) AppendEvent(_ context.Context, e *eventlogdomain.Event) error {
	e.Seq = l.next.Add(1)
	return nil
}

func (l *fakeLog) AppendEventForAll(ctx context.Context, e, _ eventlogdomain.Event) ([]eventlogdomain.Event, error) {
	err := l.AppendEvent(ctx, &e)
	return []eventlogdomain.Event{e}, err
}

func (l *fakeLog) commit(events []int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range events {
		l.committed[s] = true
	}
}

// after returns the committed numbers in (from, upTo], in order.
func (l *fakeLog) after(from, upTo int64) []int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []int64
	for s := range l.committed {
		if s > from && s <= upTo {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return out
}

// writer runs transactions that append one to three events, yield so that
// commits interleave, and roll back every fifth time.
func (l *fakeLog) writer(t *testing.T, b *Bus, id, txs int) {
	for i := range txs {
		tx := b.Batch()
		var seqs []int64
		for range 1 + (id+i)%3 {
			e, err := tx.Append(ctx, l, eventlogdomain.Event{Owner: "o"})
			if err != nil {
				t.Error(err)
			}
			seqs = append(seqs, e.Seq)
			runtime.Gosched()
		}
		if (id+i)%5 == 0 {
			tx.Abort()
			continue
		}
		l.commit(seqs) // storage commits first, then the bus hears of it
		runtime.Gosched()
		tx.Commit()
	}
}

// reader is a client: it may resume from a cursor, reads the log up to the
// subscription's From, then takes live events.
type reader struct {
	cursor int64
	sub    *Subscription
	got    []int64
}

func (r *reader) start(b *Bus, l *fakeLog, cursor int64) {
	r.cursor, r.sub = cursor, b.Subscribe(1<<16)
	r.got = l.after(cursor, r.sub.From)
}

// finish takes every live event, unfiltered: a repeat or an out-of-order
// number shows up as a mismatch.
func (r *reader) finish() {
	defer r.sub.Close()
	r.got = append(r.got, drain(r.sub)...)
}

func TestBusStressExactlyOnceInOrder(t *testing.T) {
	const writers, txs, resumers = 16, 150, 8
	l := &fakeLog{committed: map[int64]bool{}}
	b := NewBus(0)
	readers := make([]*reader, 4, 4+resumers)
	for i := range readers {
		readers[i] = &reader{}
		readers[i].start(b, l, 0)
	}
	var wg sync.WaitGroup
	for w := range writers {
		wg.Go(func() { l.writer(t, b, w, txs) })
	}
	var mu sync.Mutex
	for range resumers {
		wg.Go(func() {
			// Resume from wherever a client could have got to.
			r := &reader{}
			r.start(b, l, b.Released())
			mu.Lock()
			readers = append(readers, r)
			mu.Unlock()
		})
	}
	wg.Wait()
	for _, r := range readers {
		r.finish()
		want := l.after(r.cursor, 1<<62)
		if !slices.Equal(r.got, want) {
			t.Fatalf("reader from %d got %d events, want %d (exactly once, in order)", r.cursor, len(r.got), len(want))
		}
	}
	if len(l.committed) == 0 || b.Released() != slices.Max(l.after(0, 1<<62)) {
		t.Fatalf("released %d of %d committed", b.Released(), len(l.committed))
	}
}
