package notify

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// countedPosition counts how often the position is written.
type countedPosition struct {
	mu sync.Mutex
	savedPosition
	writes int
}

func (p *countedPosition) now() (value string, writes int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return string(p.savedPosition), p.writes
}

func (p *countedPosition) SetSetting(ctx context.Context, key, value string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.writes++
	return p.savedPosition.SetSetting(ctx, key, value)
}

// While the server runs it saves how far it is, at most once a minute and only
// when that changed, and never past an event it has not handled: a server that
// ends without a stop leaves the next one neither much to go through again nor
// a gap.
func TestThePositionIsSavedWhileTheServerRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		position := &countedPosition{}
		bus := eventlog.NewBus(0)
		reached, goOn := make(chan struct{}), make(chan struct{})
		repo := &lagRepo{claimed: make(chan int64, 100), before: func(seq int64) {
			if seq == 11 {
				close(reached)
				<-goOn
			}
		}}
		d := &dispatcher{settings: position, s: NewService(Deps{Repo: repo, Events: &lagEvents{}, Clock: kernel.SystemClock{}, Log: slog.New(slog.DiscardHandler)}),
			queues: map[kernel.OwnerID]chan eventlogdomain.Event{}}
		done := make(chan struct{})
		sub := bus.Subscribe(busQueue)
		go func() { d.follow(ctx, bus, sub); close(done) }()
		publish := func(seq int64, owner kernel.OwnerID) {
			batch := bus.Batch()
			if _, err := batch.Append(ctx, fixedSeq(seq), eventlogdomain.Event{Owner: owner, Kind: eventlogdomain.EventDeviceSignedIn, At: time.Now()}); err != nil {
				t.Fatal(err)
			}
			batch.Commit()
		}
		is := func(when, want string, writes int) {
			t.Helper()
			synctest.Wait()
			if got, n := position.now(); got != want || n != writes {
				t.Errorf("%s: position %q after %d writes, want %q after %d", when, got, n, want, writes)
			}
		}
		is("at the first start", "0", 1)
		for seq := int64(1); seq <= 10; seq++ {
			publish(seq, "o_1")
		}
		is("right after ten events", "0", 1)
		time.Sleep(TickEvery + time.Second)
		is("a minute later", "10", 2)
		time.Sleep(10 * TickEvery)
		is("after ten quiet minutes", "10", 2)

		publish(11, "o_1")
		<-reached
		publish(12, "o_1")
		publish(13, "o_2")
		time.Sleep(TickEvery)
		is("while the eleventh is being handled", "10", 2)
		close(goOn)
		time.Sleep(TickEvery)
		is("when all are handled", "13", 3)
		stop()
		<-done
		is("after a stop with nothing new", "13", 3)
	})
}
