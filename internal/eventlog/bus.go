package eventlog

import (
	"container/heap"
	"sync"
)

// Bus fans committed events out to subscribers in this process, in sequence
// order, and never past a sequence number that might still commit (issue #27).
//
// Why ordering is needed: storage numbers an event when it is appended, inside
// the writer's transaction, but transactions commit in any order. If one
// transaction appends 100 and another 101, the second can commit first. A
// subscriber that forwarded 101 and moved its cursor (a stream's Last-Event-ID,
// an agent's reply cursor) to 101 would never see 100.
//
// How: a writer opens a Batch before it appends its first event and closes it
// once its transaction has ended (Commit with the events, or Abort). Opening
// records the batch's floor: the highest number committed so far. Storage hands
// out numbers in increasing order, so every number a batch can receive is above
// its floor, and every number at or below the lowest floor of the open batches
// is settled: committed and reported, or never going to commit. The bus holds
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
// writer, a Postgres identity without a per-session cache).
//
// Publishing never blocks: a subscriber whose buffer is full is marked lagged
// and must reload from the log.
type Bus struct {
	mu       sync.Mutex
	subs     map[*Subscription]struct{}
	open     map[*Batch]struct{}
	held     seqHeap
	reported int64 // highest number committed and handed to the bus
	released int64 // highest number delivered to subscribers
}

// Subscription receives events on C, in increasing sequence order. When
// Lagged is closed, events were dropped and the subscriber should catch up
// from storage.
type Subscription struct {
	C      <-chan Event
	Lagged <-chan struct{}
	// From is the bus's released number when the subscription was opened.
	// Every event at or below it is committed and in storage; every event
	// above it arrives on C. A stream reads storage up to From, then follows C.
	From int64

	c      chan Event
	lagged chan struct{}
	once   sync.Once
	bus    *Bus
}

// NewBus returns a bus with no subscribers. released is the highest number
// already in storage when the process starts (no transaction is open then).
func NewBus(released int64) *Bus {
	return &Bus{subs: map[*Subscription]struct{}{}, open: map[*Batch]struct{}{}, reported: released, released: released}
}

// Subscribe returns a subscription with a buffer of size n.
func (b *Bus) Subscribe(n int) *Subscription {
	s := &Subscription{c: make(chan Event, n), lagged: make(chan struct{}), bus: b}
	s.C, s.Lagged = s.c, s.lagged
	b.mu.Lock()
	s.From = b.released
	b.subs[s] = struct{}{}
	b.mu.Unlock()
	return s
}

// Close stops delivery. It is safe to call more than once.
func (s *Subscription) Close() {
	s.bus.mu.Lock()
	delete(s.bus.subs, s)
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

// Len is the number of live subscriptions (for tests and metrics).
func (b *Bus) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.subs)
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
		e := heap.Pop(&b.held).(Event)
		b.deliver(e)
		b.released = max(b.released, e.Seq)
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

func (b *Bus) deliver(e Event) {
	for s := range b.subs {
		select {
		case s.c <- e:
		default:
			s.once.Do(func() { close(s.lagged) })
		}
	}
}

// seqHeap orders held events by sequence number.
type seqHeap []Event

func (h seqHeap) Len() int           { return len(h) }
func (h seqHeap) Less(i, j int) bool { return h[i].Seq < h[j].Seq }
func (h seqHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *seqHeap) Push(x any)        { *h = append(*h, x.(Event)) }
func (h *seqHeap) Pop() any {
	old := *h
	e := old[len(old)-1]
	*h = old[:len(old)-1]
	return e
}
