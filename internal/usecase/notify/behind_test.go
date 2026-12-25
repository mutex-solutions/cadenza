package notify

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Many events at once, more than an account's queue and a page of the log
// hold, are all handled, once each and in order, while its worker is busy
// with the first; a failed read of the log is tried again.
func TestManyEventsAtOnceAreAllHandled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	const total = ownerQueue + catchUpPage + 40
	events := &lagEvents{fails: 1}
	for seq := int64(1); seq <= 2*total; seq++ {
		owner := kernel.OwnerID("o_1")
		if seq%2 == 0 {
			owner = "o_2" // another account's events lie between
		}
		events.events = append(events.events, eventlogdomain.Event{Seq: seq, Owner: owner, Kind: eventlogdomain.EventDeviceSignedIn})
	}
	busy, release := make(chan struct{}), make(chan struct{})
	repo := &lagRepo{claimed: make(chan int64, 4*total)}
	repo.before = func(seq int64) {
		if seq == 1 {
			close(busy)
			<-release
		}
	}
	d := &dispatcher{s: NewService(Deps{Repo: repo, Events: events, Clock: kernel.SystemClock{},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}), queues: map[kernel.OwnerID]chan eventlogdomain.Event{}}
	for i, e := range events.events {
		if e.Owner == "o_1" {
			d.route(ctx, e)
		}
		if i == 0 {
			<-busy
		}
	}
	close(release)
	next := func() int64 {
		t.Helper()
		select {
		case seq := <-repo.claimed:
			return seq
		case <-time.After(10 * time.Second):
			t.Fatal("an event was not handled")
			return 0
		}
	}
	for want := int64(1); want < 2*total; want += 2 {
		if got := next(); got != want {
			t.Fatalf("handled event %d, want %d", got, want)
		}
	}
	// The next event is handled whether the worker still catches up, and reads
	// it from the log, or takes it from the queue. The log has it first, as the
	// bus hands out stored events only.
	last := eventlogdomain.Event{Seq: 2*total + 1, Owner: "o_1", Kind: eventlogdomain.EventDeviceSignedIn}
	events.mu.Lock()
	events.events = append(events.events, last)
	events.mu.Unlock()
	d.route(ctx, last)
	if got := next(); got != 2*total+1 {
		t.Fatalf("handled event %d after catching up", got)
	}
	cancel()
	d.wg.Wait()
}

// heldDispatcher's worker says when it is at event 1 or 2, and stays there
// until released.
func heldDispatcher(events *lagEvents) (d *dispatcher, repo *lagRepo, busy, release chan struct{}) {
	busy, release = make(chan struct{}, 2), make(chan struct{}) // room for both, so a test may end without listening
	repo = &lagRepo{claimed: make(chan int64, 4*ownerQueue)}
	repo.before = func(seq int64) {
		if seq <= 2 {
			busy <- struct{}{}
			<-release
		}
	}
	d = &dispatcher{s: NewService(Deps{Repo: repo, Events: events, Clock: kernel.SystemClock{},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}), queues: map[kernel.OwnerID]chan eventlogdomain.Event{}}
	return d, repo, busy, release
}

// When the bus itself fell behind while an account's queue is full, what is
// read back from the log and the live events after it stay in order.
func TestBusCatchUpKeepsAFullQueuesOrder(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	const total = ownerQueue + 4
	events := &lagEvents{}
	for seq := int64(1); seq <= total; seq++ {
		events.events = append(events.events, eventlogdomain.Event{Seq: seq, Owner: "o_1", Kind: eventlogdomain.EventDeviceSignedIn})
	}
	d, repo, busy, release := heldDispatcher(events)
	defer d.wg.Wait()
	defer cancel()
	d.route(ctx, events.events[0])
	<-busy
	for _, e := range events.events[1 : total-2] {
		d.route(ctx, e) // the last of these finds the queue full
	}
	release <- struct{}{}
	<-busy // the second is being handled, so the queue has room for one again
	if err := d.catchUp(ctx, total-2, total-1); err != nil {
		t.Fatal(err)
	}
	d.route(ctx, events.events[total-1])
	close(release)
	for want := int64(1); want <= total; want++ {
		select {
		case got := <-repo.claimed:
			if got != want {
				t.Fatalf("handled event %d, want %d", got, want)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("event %d was not handled", want)
		}
	}
}

// Reading the bus's events back doesn't wait for an account whose queue is
// full: another account's events after them are handled meanwhile.
func TestBusCatchUpDoesNotWaitForAFullQueue(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	const last = ownerQueue + 10
	events := &lagEvents{}
	for seq := int64(1); seq <= last; seq++ {
		owner := kernel.OwnerID("o_1")
		if seq == last {
			owner = "o_2"
		}
		events.events = append(events.events, eventlogdomain.Event{Seq: seq, Owner: owner, Kind: eventlogdomain.EventDeviceSignedIn})
	}
	d, repo, busy, release := heldDispatcher(events)
	defer d.wg.Wait()
	defer cancel()
	defer close(release)
	caught := make(chan error, 1)
	go func() { caught <- d.catchUp(ctx, 0, last) }()
	<-busy
	select {
	case got := <-repo.claimed:
		if got != last {
			t.Fatalf("handled event %d, want the other account's", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the other account waits for the full queue")
	}
	if err := <-caught; err != nil {
		t.Fatal(err)
	}
}
