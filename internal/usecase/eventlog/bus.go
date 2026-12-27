package eventlog

import (
	"container/heap"
	"log/slog"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Bus fans committed events out to subscribers in this process, in sequence
// order, and never past a sequence number that might still commit.
//
// Why ordering is needed: storage numbers an event when it is appended, inside
// the writer's transaction, but transactions commit in any order. If one
// transaction appends 100 and another 101, the second can commit first. A
// subscriber that forwarded 101 and moved its cursor (a stream's Last-Event-ID,
// an agent's reply cursor) to 101 would never see 100.
//
// How: a writer opens a Batch before it appends its first event and closes it
// once its transaction has ended (Commit with the events, or Abort). Opening
// records the batch's floor: the highest number reported to the bus so far (at
// most the highest committed, so the floor is conservative). Every reported
// number was handed out before the batch opened, and storage hands out numbers
// in increasing order, so every number a batch can receive is above its floor.
// Every number at or below the lowest floor of the open batches is therefore
// settled: committed and reported, or never going to commit. The bus holds
// reported events in a min-heap and releases them in order up to that horizon,
// and beyond it while the numbers run on without a gap (all of them when no
// batch is open).
//
// Gaps never stall it: a rolled-back transaction or a failed insert can skip a
// number for good, but the bus waits for open batches to close, never for a
// particular number. An event waits only when a number below it is missing,
// and then at most until the batches opened before it was reported close;
// later writers never hold it back.
//
// The guarantee holds while this process is the only writer and storage numbers
// increase in the order they are handed out (SQLite AUTOINCREMENT under its one
// writer, a Postgres identity with a cache of 1). Storage checks both when the
// server starts (ClaimWriter in the sqlstore adapters).
//
// A batch that stays open holds back every later event that follows a gap. A
// transaction ends on its own, but one that hangs is logged once it has been
// open for StallWarning while events wait behind it.
//
// Publishing never blocks: a subscriber whose buffer is full is marked lagged
// and must reload from the log.
type Bus struct {
	mu sync.Mutex
	// subs are the subscriptions by the account they follow, "" for all, so
	// an event costs only those that want it, however many streams are open.
	subs     map[kernel.OwnerID]map[*Subscription]struct{}
	open     map[*Batch]struct{}
	held     seqHeap
	reported int64  // highest number committed and handed to the bus
	released int64  // highest number delivered to subscribers
	lagged   uint64 // subscriptions dropped for falling behind, since start
	clock    kernel.Clock
	log      *slog.Logger
}

// StallWarning is how long a batch may stay open, while events wait behind
// it, before the bus logs a warning.
const StallWarning = 10 * time.Second

// Option configures a Bus.
type Option func(*Bus)

// WithClock sets the clock that times open batches (tests use a fake one).
func WithClock(c kernel.Clock) Option { return func(b *Bus) { b.clock = c } }

// WithLog sets where stalled batches are reported.
func WithLog(l *slog.Logger) Option { return func(b *Bus) { b.log = l } }

// Subscription receives events on C, in increasing sequence order. When
// Lagged is closed, events were dropped and the subscriber should catch up
// from storage.
type Subscription struct {
	C      <-chan eventlogdomain.Event
	Lagged <-chan struct{}
	// From is the bus's released number when the subscription was opened.
	// Every event at or below it is committed and in storage; every matching
	// event above it arrives on C. A stream reads storage up to From, then follows C.
	From int64

	c                 chan eventlogdomain.Event
	lagged            chan struct{}
	once              sync.Once
	bus               *Bus
	owner             kernel.OwnerID
	kind, ref, thread string
}

// NewBus returns a bus with no subscribers. released is the highest number
// already in storage when the process starts (no transaction is open then).
func NewBus(released int64, opts ...Option) *Bus {
	b := &Bus{subs: map[kernel.OwnerID]map[*Subscription]struct{}{}, open: map[*Batch]struct{}{}, reported: released, released: released,
		clock: kernel.SystemClock{}, log: slog.Default()}
	for _, o := range opts {
		o(b)
	}
	return b
}

// Subscribe returns a subscription to every account's events with a buffer of
// size n.
func (b *Bus) Subscribe(n int) *Subscription { return b.SubscribeTo("", n) }

// SubscribeTo is Subscribe for one account's events: what others do can't fill
// its buffer. One change to an artifact with many people is an event for each.
func (b *Bus) SubscribeTo(owner kernel.OwnerID, n int) *Subscription {
	return b.subscribe(owner, n, "", "", "")
}

// SubscribeChange wakes one waiter only for changes of kind, optionally
// narrowed to one reference or thread. A missed change prompts a fresh read, not replay.
func (b *Bus) SubscribeChange(owner kernel.OwnerID, kind, ref, thread string) *Subscription {
	n := 4
	if ref == "" && thread == "" {
		// A post wait follows all questions until its first read identifies the thread.
		n = 64
	}
	return b.subscribe(owner, n, kind, ref, thread)
}

func (b *Bus) subscribe(owner kernel.OwnerID, n int, kind, ref, thread string) *Subscription {
	s := &Subscription{c: make(chan eventlogdomain.Event, n), lagged: make(chan struct{}), bus: b, owner: owner, kind: kind, ref: ref, thread: thread}
	s.C, s.Lagged = s.c, s.lagged
	b.mu.Lock()
	s.From = b.released
	if b.subs[owner] == nil {
		b.subs[owner] = map[*Subscription]struct{}{}
	}
	b.subs[owner][s] = struct{}{}
	b.mu.Unlock()
	return s
}

// LimitToThread narrows future delivery without discarding changes queued
// during the first read. The caller still checks those changes itself.
func (s *Subscription) LimitToThread(thread string) {
	s.bus.mu.Lock()
	s.thread = thread
	s.bus.mu.Unlock()
}

// Close stops delivery. It is safe to call more than once.
func (s *Subscription) Close() {
	s.bus.mu.Lock()
	delete(s.bus.subs[s.owner], s)
	if len(s.bus.subs[s.owner]) == 0 {
		delete(s.bus.subs, s.owner)
	}
	s.bus.mu.Unlock()
}

// Released is the highest number delivered to subscribers. Every event at or
// below it is committed, so a reader that stops there never skips one that
// commits later.
func (b *Bus) Released() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.released
}

// OpenBatches is the number of batches not yet closed (for tests and metrics).
func (b *Bus) OpenBatches() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.open)
}

// Stats is a snapshot of the bus, for metrics.
type Stats struct {
	Subscribers int    // live subscriptions (streams, waiting agents, notifications)
	OpenBatches int    // writers whose transaction has not ended
	Held        int    // events waiting for an earlier number to settle
	Lag         int64  // highest number reported minus highest delivered
	Lagged      uint64 // subscriptions dropped for falling behind, since start
}

// Stats returns the bus's counts at this moment.
func (b *Bus) Stats() Stats {
	b.mu.Lock()
	defer b.mu.Unlock()
	return Stats{Subscribers: b.subscribers(), OpenBatches: len(b.open), Held: b.held.Len(),
		Lag: b.reported - b.released, Lagged: b.lagged}
}

// Len is the number of live subscriptions (for tests and metrics).
func (b *Bus) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.subscribers()
}

// subscribers counts the live subscriptions. The caller holds mu.
func (b *Bus) subscribers() int {
	n := 0
	for _, of := range b.subs {
		n += len(of)
	}
	return n
}

// release delivers held events that no open batch can precede. The caller
// holds mu.
//
// Every number at or below max(horizon, released) is settled. The next held
// event may also go when it is the very next number: no open batch can own a
// number between the settled ones and it. That is the common case (no gap),
// so a writer that opened its batch a moment before an earlier one committed
// does not hold that earlier one back.
func (b *Bus) release() {
	horizon, bounded := b.horizon()
	for b.held.Len() > 0 {
		next := b.held[0].Seq
		if bounded && next > max(horizon, b.released)+1 {
			return
		}
		e := heap.Pop(&b.held).(eventlogdomain.Event)
		b.deliver(e)
		b.released = max(b.released, e.Seq)
	}
}

// warnStalled logs, once per batch, an open batch that has held events back
// for StallWarning. It runs whenever a batch closes, so a stall is noticed as
// soon as anything else is written. The caller holds mu.
func (b *Bus) warnStalled() {
	if b.held.Len() == 0 {
		return
	}
	now := b.clock.Now()
	for t := range b.open {
		if age := now.Sub(t.openedAt); age >= StallWarning && !t.warned {
			t.warned = true
			b.log.Warn("a transaction has been open a long time; live events wait behind it",
				"open_for", age.Round(time.Second), "held_events", b.held.Len(), "floor", t.floor)
		}
	}
}

// horizon is the lowest floor of the open batches; false when none is open.
func (b *Bus) horizon() (int64, bool) {
	first, low := true, int64(0)
	for t := range b.open {
		if first || t.floor < low {
			first, low = false, t.floor
		}
	}
	return low, !first
}

func (b *Bus) deliver(e eventlogdomain.Event) {
	b.deliverTo(b.subs[""], e)
	if e.Owner != "" {
		b.deliverTo(b.subs[e.Owner], e)
	}
}

func (b *Bus) deliverTo(subs map[*Subscription]struct{}, e eventlogdomain.Event) {
	for s := range subs {
		if (s.kind != "" && s.kind != e.Kind) || (s.ref != "" && s.ref != e.RefID) ||
			(s.thread != "" && s.thread != e.ThreadID) {
			continue
		}
		select {
		case s.c <- e:
		default:
			s.once.Do(func() {
				b.lagged++
				close(s.lagged)
			})
		}
	}
}

// seqHeap orders held events by sequence number.
type seqHeap []eventlogdomain.Event

func (h seqHeap) Len() int           { return len(h) }
func (h seqHeap) Less(i, j int) bool { return h[i].Seq < h[j].Seq }
func (h seqHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *seqHeap) Push(x any)        { *h = append(*h, x.(eventlogdomain.Event)) }
func (h *seqHeap) Pop() any {
	old := *h
	e := old[len(old)-1]
	*h = old[:len(old)-1]
	return e
}
