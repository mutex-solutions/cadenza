package notify_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// tarpit is a push provider whose "tarpit" endpoints never answer, as a
// hostile member's endpoint might; it records what reached the others.
type tarpit struct {
	mu   sync.Mutex
	sent []string
}

func (p *tarpit) Provider() string { return notify.ProviderWebPush }

func (p *tarpit) Send(ctx context.Context, token json.RawMessage, _ notify.Message) (notify.Result, error) {
	if strings.Contains(string(token), "tarpit") {
		<-ctx.Done()
		return notify.Result{}, ctx.Err()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sent = append(p.sent, string(token))
	return notify.Result{}, nil
}

func (p *tarpit) reached() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.sent)
}

func TestOneAccountsEndpointCannotStallAnother(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	push := &tarpit{}
	svc := notify.NewService(notify.Deps{Repo: e.Store.Notify(), Senders: []notify.Sender{push}, Describe: usecase.Describer(e.Library, e.Sharing),
		Counter: e.Library, Events: e.Store.Events(), Clock: e.Clock, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	register := func(who kernel.OwnerID, endpoint string) {
		if _, err := svc.Register(ctx, who, "", notify.DeviceInput{Provider: notify.ProviderWebPush, Token: json.RawMessage(`{"endpoint":"` + endpoint + `"}`)}); err != nil {
			t.Fatal(err)
		}
	}
	register(owner, "https://push.test/tarpit")
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { svc.Run(runCtx, e.Bus, e.Store.Settings()); close(done) }()
	defer func() { cancel(); <-done }()
	for e.Bus.Len() == 0 {
		time.Sleep(time.Millisecond)
	}
	if _, err := e.SignIn(owner); err != nil { // the owner's notice goes to the tarpit
		t.Fatal(err)
	}
	bob, _ := e.Member(t, "bob@example.com", "member")
	register(bob, "https://push.test/bob")
	if _, err := e.SignIn(bob); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(notify.SendTimeout / 2)
	for push.reached() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if push.reached() == 0 {
		t.Fatal("another account's tarpit endpoint held back this account's notice")
	}
}

func TestQuietHoursNeverHoldANewSignIn(t *testing.T) {
	e, owner, _ := setup(t)
	set := notifydomain.DefaultPreferences()
	set.Quiet = notifydomain.QuietHours{On: true, Start: "08:00", End: "10:00", TimeZone: "UTC"} // the clock starts at 09:00 UTC
	if _, err := e.Notify.SaveSettings(ctx, owner, set); err != nil {
		t.Fatal(err)
	}
	sub := e.Bus.Subscribe(20)
	defer sub.Close()
	if _, err := e.SignIn(owner); err != nil {
		t.Fatal(err)
	}
	drain(t, e, sub)
	msgs := e.Push.Messages()
	if len(msgs) != 1 || msgs[0].Kind != notifydomain.KindDevice {
		t.Fatalf("a new sign-in is told at once, even in quiet hours: %+v", msgs)
	}
}

func TestDevicesPerAccountAreCapped(t *testing.T) {
	e, owner, _ := setup(t) // one device already
	for i := 1; i < notify.MaxDevices; i++ {
		tok := json.RawMessage(`{"endpoint":"https://push.test/` + strings.Repeat("x", i) + `"}`)
		if _, err := e.Notify.Register(ctx, owner, "", notify.DeviceInput{Provider: "webpush", Token: tok}); err != nil {
			t.Fatal(err)
		}
	}
	_, err := e.Notify.Register(ctx, owner, "", notify.DeviceInput{Provider: "webpush", Token: json.RawMessage(`{"endpoint":"https://push.test/one-more"}`)})
	if !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("device %d: %v", notify.MaxDevices+1, err)
	}
}
