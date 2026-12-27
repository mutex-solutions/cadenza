package eventlog

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
)

var ctx = context.Background()

// number is a fake store that gives the next appended event the number set
// in it, so a test decides the order in which numbers are handed out.
type number int64

func (n number) AppendEvent(_ context.Context, e *eventlogdomain.Event) error {
	e.Seq = int64(n)
	return nil
}

func (n number) AppendEventForAll(ctx context.Context, e, _ eventlogdomain.Event) ([]eventlogdomain.Event, error) {
	err := n.AppendEvent(ctx, &e)
	return []eventlogdomain.Event{e}, err
}

type failing struct{}

func (failing) AppendEvent(context.Context, *eventlogdomain.Event) error {
	return errors.New("insert failed")
}

func (failing) AppendEventForAll(context.Context, eventlogdomain.Event, eventlogdomain.Event) ([]eventlogdomain.Event, error) {
	return nil, errors.New("insert failed")
}

// appendN opens a batch and appends one event numbered seq.
func appendN(t *testing.T, b *Bus, seq int64) *Batch {
	t.Helper()
	tx := b.Batch()
	if _, err := tx.Append(ctx, number(seq), eventlogdomain.Event{Owner: "o"}); err != nil {
		t.Fatal(err)
	}
	return tx
}

// drain returns the numbers waiting on s. Delivery happens inside Commit, so
// whatever was released is already buffered.
func drain(s *Subscription) []int64 {
	var got []int64
	for {
		select {
		case e := <-s.C:
			got = append(got, e.Seq)
		default:
			return got
		}
	}
}

func wantSeqs(t *testing.T, s *Subscription, want ...int64) {
	t.Helper()
	if got := drain(s); !slices.Equal(got, want) {
		t.Fatalf("delivered %v, want %v", got, want)
	}
}

func TestBusDeliversInOrderToAllSubscribers(t *testing.T) {
	b := NewBus(0)
	s1, s2 := b.Subscribe(10), b.Subscribe(10)
	defer s1.Close()
	defer s2.Close()
	tx := appendN(t, b, 1)
	if _, err := tx.Append(ctx, number(2), eventlogdomain.Event{}); err != nil {
		t.Fatal(err)
	}
	tx.Commit()
	appendN(t, b, 3).Commit()
	wantSeqs(t, s1, 1, 2, 3)
	wantSeqs(t, s2, 1, 2, 3)
	if b.Released() != 3 {
		t.Fatalf("Released = %d", b.Released())
	}
}

// The transaction numbered 2 commits before the one numbered 1. Delivering 2
// first would move a stream's cursor past 1.
func TestBusHoldsLaterNumberUntilEarlierCommits(t *testing.T) {
	b := NewBus(0)
	s := b.Subscribe(10)
	defer s.Close()
	first, second := appendN(t, b, 1), appendN(t, b, 2)
	second.Commit()
	wantSeqs(t, s)
	if b.Released() != 0 {
		t.Fatalf("Released = %d while 1 may still commit", b.Released())
	}
	first.Commit()
	wantSeqs(t, s, 1, 2)
}

func TestBusDoesNotStallOnRolledBackNumber(t *testing.T) {
	b := NewBus(0)
	s := b.Subscribe(10)
	defer s.Close()
	rolledBack, next := appendN(t, b, 1), appendN(t, b, 2)
	next.Commit()
	wantSeqs(t, s)
	rolledBack.Abort() // 1 is gone for good
	wantSeqs(t, s, 2)
	appendN(t, b, 3).Commit()
	wantSeqs(t, s, 3)
}

func TestBusWaitsForBatchThatMayOwnAGap(t *testing.T) {
	b := NewBus(0)
	s := b.Subscribe(10)
	defer s.Close()
	rolledBack := appendN(t, b, 1)
	slow := b.Batch()
	if _, err := slow.Append(ctx, number(3), eventlogdomain.Event{}); err != nil {
		t.Fatal(err)
	}
	appendN(t, b, 2).Commit()
	rolledBack.Abort()
	// For all the bus knows, the open batch holds number 1, so 2 waits.
	wantSeqs(t, s)
	slow.Commit()
	wantSeqs(t, s, 2, 3)
}

func TestBusGapHeldOnlyByEarlierBatches(t *testing.T) {
	b := NewBus(0)
	s := b.Subscribe(10)
	defer s.Close()
	gap := appendN(t, b, 1) // will roll back
	appendN(t, b, 3).Commit()
	wantSeqs(t, s)
	// A batch opened after 3 was reported can only get numbers above 3, so
	// it must not hold 3 back once the earlier batch is gone.
	later := appendN(t, b, 4)
	gap.Abort()
	wantSeqs(t, s, 3)
	later.Commit()
	wantSeqs(t, s, 4)
}

func TestBusNextNumberIsNotHeldByLaterBatch(t *testing.T) {
	b := NewBus(5)
	s := b.Subscribe(10)
	defer s.Close()
	first := appendN(t, b, 6)
	open := b.Batch()
	if _, err := open.Append(ctx, number(7), eventlogdomain.Event{}); err != nil {
		t.Fatal(err)
	}
	first.Commit() // 6 follows the released 5 with no gap
	wantSeqs(t, s, 6)
	open.Abort()
}

func TestBatchCloseIsIdempotentAndSafeUnopened(t *testing.T) {
	b := NewBus(0)
	s := b.Subscribe(10)
	defer s.Close()
	unused := b.Batch()
	unused.Abort()
	unused.Commit()
	tx := appendN(t, b, 1)
	tx.Commit()
	tx.Abort() // the deferred Abort after Commit
	tx.Commit()
	wantSeqs(t, s, 1)
}

func TestFailedAppendStillClosesTheBatch(t *testing.T) {
	b := NewBus(0)
	s := b.Subscribe(10)
	defer s.Close()
	tx := b.Batch()
	if _, err := tx.Append(ctx, failing{}, eventlogdomain.Event{}); err == nil {
		t.Fatal("want the store's error")
	}
	appendN(t, b, 2).Commit()
	wantSeqs(t, s) // the failed insert may have used number 1
	tx.Abort()
	wantSeqs(t, s, 2)
}

func TestSubscriptionStartsAtReleased(t *testing.T) {
	b := NewBus(41)
	if s := b.Subscribe(1); s.From != 41 {
		t.Fatalf("From = %d, want the seed", s.From)
	}
	appendN(t, b, 42).Commit()
	held := appendN(t, b, 44)
	appendN(t, b, 45).Commit()
	s := b.Subscribe(10)
	defer s.Close()
	if s.From != 42 {
		t.Fatalf("From = %d, want 42: 45 waits for 44", s.From)
	}
	held.Commit()
	wantSeqs(t, s, 44, 45)
}

func TestBusMarksSlowSubscriberLaggedWithoutBlocking(t *testing.T) {
	b := NewBus(0)
	s := b.Subscribe(1)
	defer s.Close()
	for seq := int64(1); seq <= 3; seq++ {
		appendN(t, b, seq).Commit()
	}
	select {
	case <-s.Lagged:
	default:
		t.Fatal("subscriber should be marked lagged")
	}
	if b.Released() != 3 {
		t.Fatalf("Released = %d: a full subscriber must not hold the bus", b.Released())
	}
}

func TestCloseStopsDelivery(t *testing.T) {
	b := NewBus(0)
	s := b.Subscribe(1)
	s.Close()
	s.Close() // twice is fine
	if b.Len() != 0 {
		t.Fatalf("Len = %d after Close", b.Len())
	}
	appendN(t, b, 1).Commit()
	wantSeqs(t, s)
}

func TestBusStats(t *testing.T) {
	b := NewBus(0)
	slow := b.Subscribe(1)
	defer slow.Close()
	first, second := appendN(t, b, 1), appendN(t, b, 2)
	second.Commit()
	got := b.Stats()
	if got != (Stats{Subscribers: 1, OpenBatches: 1, Held: 1, Lag: 2}) {
		t.Fatalf("while 1 may still commit: %+v", got)
	}
	first.Commit()
	if got := b.Stats(); got != (Stats{Subscribers: 1, Lagged: 1}) {
		t.Fatalf("after both: %+v", got)
	}
}

func TestBusWaitOnlyReceivesMatchingChanges(t *testing.T) {
	b := NewBus(0)
	one := b.SubscribeChange("alice", "answer", "q1", "")
	defer one.Close()
	anyQuestion := b.SubscribeChange("alice", "answer", "", "")
	defer anyQuestion.Close()
	thread := b.SubscribeChange("alice", "answer", "", "")
	defer thread.Close()
	thread.LimitToThread("plan")
	all := b.SubscribeTo("alice", 4)
	defer all.Close()
	events := []eventlogdomain.Event{
		{Owner: "bob", Kind: "answer", RefID: "q1"},
		{Owner: "alice", Kind: "post", RefID: "q1"},
		{Owner: "alice", Kind: "answer", RefID: "q2", ThreadID: "plan"},
		{Owner: "alice", Kind: "answer", RefID: "q1", ThreadID: "notes"},
	}
	batch := b.Batch()
	defer batch.Abort()
	for i, event := range events {
		if _, err := batch.Append(t.Context(), number(i+1), event); err != nil {
			t.Fatal(err)
		}
	}
	batch.Commit()
	wantSeqs(t, thread, 3)
	if len(one.C) != 1 || len(anyQuestion.C) != 2 || len(all.C) != 3 {
		t.Fatalf("one=%d any=%d all=%d", len(one.C), len(anyQuestion.C), len(all.C))
	}
	if event := <-one.C; event.Seq != 4 {
		t.Fatalf("wrong update: %+v", event)
	}
}
