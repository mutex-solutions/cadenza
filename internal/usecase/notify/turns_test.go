package notify

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

type firstPosts struct{ Describer }

func (firstPosts) Describe(_ context.Context, e eventlogdomain.Event) (library.EventInfo, error) {
	return library.EventInfo{ThreadID: e.ThreadID, FirstPost: true}, nil
}

// A version that waited out its moment behind a slow send is handled before a
// later one of the same artifact, whether that is in the queue or, when the
// queue was full, in the event log.
func TestVersionsOfAnArtifactAreHandledInOrderBehindASlowSend(t *testing.T) {
	for name, between := range map[string]int{"in the queue": 0, "in the event log": ownerQueue} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			clock := kernel.NewFakeClock(time.Unix(1_700_000_000, 0))
			sending, sent := make(chan struct{}), make(chan struct{})
			repo := &lagRepo{claimed: make(chan int64, 2*ownerQueue)}
			repo.before = func(seq int64) {
				if seq == 2 {
					close(sending)
					<-sent
				}
			}
			events := &lagEvents{}
			d := &dispatcher{s: NewService(Deps{Repo: repo, Events: events, Clock: clock, Describe: firstPosts{}, Log: slog.New(slog.DiscardHandler)}),
				queues: map[kernel.OwnerID]chan eventlogdomain.Event{}}
			defer d.wg.Wait()
			defer cancel()
			add := func(kind, thread string) {
				e := eventlogdomain.Event{Seq: int64(len(events.events) + 1), Owner: "o_1", Kind: kind, ThreadID: thread, At: clock.Now()}
				events.events = append(events.events, e)
				d.route(ctx, e)
			}
			add(eventlogdomain.EventPostAdded, "t_1")
			add(eventlogdomain.EventDeviceSignedIn, "")
			<-sending
			clock.Advance(3 * time.Minute)
			for range between {
				add(eventlogdomain.EventDeviceSignedIn, "")
			}
			add(eventlogdomain.EventPostAdded, "t_1")
			later := int64(len(events.events))
			clock.Advance(time.Minute)
			close(sent)
			for {
				select {
				case seq := <-repo.claimed:
					if seq == 1 {
						return
					}
					if seq == later {
						t.Fatal("the later version was handled first")
					}
				case <-time.After(10 * time.Second):
					t.Fatal("the first version was not handled")
				}
			}
		})
	}
}
