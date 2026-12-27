package notify_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// countedReads counts how often a device is read by itself.
type countedReads struct {
	notifydomain.Repo
	reads int
}

func (r *countedReads) GetDevice(ctx context.Context, owner kernel.OwnerID, id string) (*notifydomain.Device, error) {
	r.reads++
	return r.Repo.GetDevice(ctx, owner, id)
}

// duringCount runs do while a send counts what needs the owner.
type duringCount struct{ do func() }

func (c duringCount) NeedsYou(context.Context, kernel.OwnerID) (int, error) {
	c.do()
	return 1, nil
}

// A question sent again goes by the device as it is when it is sent, and
// reads it once.
func TestARetryAsksTheDeviceAsItIsNow(t *testing.T) {
	for _, remove := range []bool{false, true} {
		e, owner, a := setup(t)
		sub := e.Bus.Subscribe(100)
		defer sub.Close()
		e.Push.Fail = errors.New("503")
		_, err := e.Library.Ask(ctx, a, library.AskInput{Title: "Plan", Text: "Ship?", Waiting: true, RetryID: "ask"})
		noErr(t, err)
		drain(t, e, sub)
		e.Push.Fail = nil
		list, err := e.Notify.Devices(ctx, owner)
		noErr(t, err)
		repo := &countedReads{Repo: e.Store.Notify()}
		count := duringCount{func() {
			if remove {
				noErr(t, e.Notify.Remove(ctx, owner, list.Devices[0].ID))
			}
		}}
		svc := notify.NewService(notify.Deps{Repo: repo, Clock: e.Clock, Describe: e.Library, Counter: count,
			Senders: []notify.Sender{e.Push}, Log: slog.New(slog.DiscardHandler)})
		e.Clock.Advance(time.Minute)
		noErr(t, svc.Tick(ctx))
		if n := len(e.Push.Messages()); remove && n != 0 || !remove && n != 1 {
			t.Errorf("removed=%v: %d deliveries", remove, n)
		}
		if repo.reads != 1 {
			t.Errorf("removed=%v: the device was read %d times, want once", remove, repo.reads)
		}
	}
}
