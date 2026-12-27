package notify_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

type blockedPhones struct {
	mu           sync.Mutex
	active, peak int
}

func (*blockedPhones) Provider() string { return "webpush" }
func (b *blockedPhones) Send(ctx context.Context, _ json.RawMessage, _ notify.Message) (notify.Result, error) {
	b.mu.Lock()
	b.active++
	b.peak = max(b.peak, b.active)
	b.mu.Unlock()
	defer func() { b.mu.Lock(); b.active--; b.mu.Unlock() }()
	select {
	case <-time.After(9 * time.Second):
		return notify.Result{}, nil
	case <-ctx.Done():
		return notify.Result{}, ctx.Err()
	}
}
func TestDevicesShareTheDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e, owner, _ := setup(t)
		b := new(blockedPhones)
		svc := notify.NewService(notify.Deps{Repo: e.Store.Notify(), Clock: e.Clock, Counter: e.Library, Senders: []notify.Sender{b}, Log: slog.New(slog.DiscardHandler)})
		for i := 1; i < notify.MaxDevices; i++ {
			token, _ := json.Marshal(i)
			_, err := svc.Register(ctx, owner, "", notify.DeviceInput{Provider: "webpush", Token: token})
			noErr(t, err)
		}
		bounded, cancel := context.WithTimeout(ctx, notify.HandleTimeout)
		defer cancel()
		n, err := svc.Test(bounded, owner)
		if n != notify.MaxDevices || err != nil || b.peak > 8 {
			t.Fatalf("reached %d of %d devices, peak %d", n, notify.MaxDevices, b.peak)
		}
	})
}
