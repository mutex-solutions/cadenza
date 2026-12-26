package notify

import (
	"context"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// Events that were committed but still waited in an owner's queue when the
// server stopped are handled after the restart: their notifications are owed.
func TestNotificationsQueuedAtAStopAreHandledAfterTheRestart(t *testing.T) {
	synctest.Test(t, restartWithQueue)
}

func restartWithQueue(t *testing.T) {
	const queued = ownerQueue + 10
	settings := new(savedPosition)
	events := &lagEvents{}
	log := slog.New(slog.DiscardHandler)
	publish := func(ctx context.Context, bus *eventlog.Bus, seq int64) {
		e := eventlogdomain.Event{Owner: "o_1", Kind: eventlogdomain.EventDeviceSignedIn, At: time.Now()}
		stored := e
		stored.Seq = seq
		events.events = append(events.events, stored)
		batch := bus.Batch()
		if _, err := batch.Append(ctx, fixedSeq(seq), e); err != nil {
			t.Fatal(err)
		}
		batch.Commit()
	}

	// The server runs: the first event's handling is under way, the rest wait.
	ctx, stop := context.WithCancel(t.Context())
	bus := eventlog.NewBus(0)
	sub := bus.Subscribe(busQueue)
	first, goOn := make(chan struct{}), make(chan struct{})
	repo := &lagRepo{claimed: make(chan int64, 2*queued), before: func(seq int64) {
		if seq == 1 {
			close(first)
			<-goOn
		}
	}}
	d := &dispatcher{settings: settings, s: NewService(Deps{Repo: repo, Events: events, Clock: kernel.SystemClock{}, Log: log}),
		queues: map[kernel.OwnerID]chan eventlogdomain.Event{}}
	done := make(chan struct{})
	go func() { d.follow(ctx, bus, sub); close(done) }()
	publish(ctx, bus, 1)
	<-first
	for seq := int64(2); seq <= queued; seq++ {
		publish(ctx, bus, seq)
	}
	synctest.Wait() // the dispatcher has queued every event
	stop()          // the server is told to stop
	close(goOn)
	<-done
	d.wg.Wait()

	// It starts again, as Run does: from what the database holds.
	ctx, stop = context.WithCancel(t.Context())
	bus = eventlog.NewBus(queued)
	sub = bus.Subscribe(busQueue)
	d = &dispatcher{settings: settings, s: NewService(Deps{Repo: repo, Events: events, Clock: kernel.SystemClock{}, Log: log}),
		queues: map[kernel.OwnerID]chan eventlogdomain.Event{}}
	repo.before = nil
	publish(ctx, bus, queued+1)
	done = make(chan struct{})
	go func() { d.follow(ctx, bus, sub); close(done) }()
	defer func() { stop(); <-done; d.wg.Wait() }()
	seen := map[int64]bool{}
	deadline := time.After(5 * time.Second)
	for !seen[queued+1] {
		select {
		case seq := <-repo.claimed:
			if seen[seq] {
				t.Fatalf("handled event %d twice", seq)
			}
			seen[seq] = true
		case <-deadline:
			t.Fatal("the event after the restart was not handled")
		}
	}
	var lost []int64
	for seq := int64(1); seq <= queued; seq++ {
		if !seen[seq] {
			lost = append(lost, seq)
		}
	}
	if len(lost) > 0 {
		t.Fatalf("%d of %d events that waited when the server stopped were never handled, though a later one was: %v", len(lost), queued, lost)
	}
}

// Once a send is claimed a restart cannot retry it. The running worker must
// therefore be allowed to finish that event, within its normal deadline.
type stopAtClaim struct {
	*lagRepo
	stop    context.CancelFunc
	bounded bool
}

func (r *stopAtClaim) ListActiveDevices(ctx context.Context, _ kernel.OwnerID) ([]notifydomain.Device, error) {
	r.stop()
	_, deadline := ctx.Deadline()
	r.bounded = deadline && ctx.Err() == nil
	return nil, nil
}

func TestStoppingDoesNotInterruptAClaimedNotification(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	repo := &stopAtClaim{lagRepo: &lagRepo{claimed: make(chan int64, 1)}, stop: stop}
	clock := kernel.NewFakeClock(time.Unix(100, 0))
	d := &dispatcher{s: NewService(Deps{Repo: repo, Clock: clock, Log: slog.New(slog.DiscardHandler)})}
	d.handle(ctx, eventlogdomain.Event{Seq: 7, Owner: "o_1", Kind: eventlogdomain.EventDeviceSignedIn, At: clock.Now()})
	if !repo.bounded {
		t.Fatal("shutdown cancelled a claimed send or left it without a deadline")
	}
}

type savedPosition string

func (p *savedPosition) GetSetting(context.Context, string) (string, error) {
	if *p == "" {
		return "", kernel.NotFound("first start")
	}
	return string(*p), nil
}
func (p *savedPosition) SetSetting(ctx context.Context, _ string, value string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	*p = savedPosition(value)
	return nil
}
