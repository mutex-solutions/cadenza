package notify

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// lagRepo records claimed event sequence numbers; notifications have no
// devices, so handling stops before any send.
type lagRepo struct {
	notifydomain.Repo
	claimed chan int64
}

func (r *lagRepo) GetNotifySettings(context.Context, kernel.OwnerID) (json.RawMessage, error) {
	return nil, kernel.NotFound("no settings")
}

func (r *lagRepo) ClaimEvent(_ context.Context, _ kernel.OwnerID, seq int64, _ time.Time) (bool, error) {
	r.claimed <- seq
	return true, nil
}

func (r *lagRepo) ListActiveDevices(context.Context, kernel.OwnerID) ([]notifydomain.Device, error) {
	return nil, nil
}

// lagEvents is the stored event log covering every owner.
type lagEvents struct {
	events []eventlogdomain.Event
}

func (l *lagEvents) ListEventsAfter(_ context.Context, after int64, limit int) ([]eventlogdomain.Event, error) {
	var out []eventlogdomain.Event
	for _, e := range l.events {
		if e.Seq > after {
			out = append(out, e)
			if len(out) == limit {
				break
			}
		}
	}
	return out, nil
}

type fixedSeq int64

func (s fixedSeq) AppendEvent(_ context.Context, e *eventlogdomain.Event) error {
	e.Seq = int64(s)
	return nil
}

// A subscriber whose buffer overflows on the bus catches up from the event
// log instead of dropping the events forever.
func TestNotificationsCatchUpFromTheLogAfterBusLag(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	bus := eventlog.NewBus(0)
	sub := bus.Subscribe(1)
	events := &lagEvents{}
	publish := func(seq int64) {
		e := eventlogdomain.Event{Owner: "o_1", Kind: eventlogdomain.EventDeviceSignedIn}
		stored := e
		stored.Seq = seq
		events.events = append(events.events, stored)
		batch := bus.Batch()
		if _, err := batch.Append(ctx, fixedSeq(seq), e); err != nil {
			t.Fatal(err)
		}
		batch.Commit()
	}
	for seq := int64(1); seq <= 3; seq++ {
		publish(seq)
	}
	select {
	case <-sub.Lagged:
	default:
		t.Fatal("a full subscription must be marked lagged")
	}
	repo := &lagRepo{claimed: make(chan int64, 16)}
	svc := NewService(Deps{Repo: repo, Events: events, Clock: kernel.SystemClock{},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	d := &dispatcher{s: svc, queues: map[kernel.OwnerID]chan eventlogdomain.Event{}}
	done := make(chan struct{})
	go func() {
		d.follow(ctx, bus, sub)
		close(done)
	}()
	seen := map[int64]bool{}
	waitFor := func(want int) {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for len(seen) < want {
			select {
			case seq := <-repo.claimed:
				seen[seq] = true
			case <-deadline:
				t.Fatalf("claimed %v, want %d events", seen, want)
			}
		}
	}
	waitFor(3)
	publish(4)
	waitFor(4)
	cancel()
	<-done
	d.wg.Wait()
	for _, seq := range []int64{1, 2, 3, 4} {
		if !seen[seq] {
			t.Fatalf("event %d was dropped: %v", seq, seen)
		}
	}
}
