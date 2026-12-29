package notify_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// One account gets only so many notifications a minute. What is past that
// is not sent and leaves one line in its delivery log; another account is
// not affected, and the next minute starts afresh.
func TestOneAccountIsSentOnlySoManyNotificationsAMinute(t *testing.T) {
	e, owner, _ := setup(t)
	for i := range notify.SendsPerMinute + 5 {
		e.Clock.Advance(time.Millisecond) // the log shows the newest first, so each line needs a time of its own
		n, err := e.Notify.Test(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		if want := i < notify.SendsPerMinute; (n == 1) != want {
			t.Fatalf("send %d reached %d devices", i+1, n)
		}
	}
	if n := len(e.Push.Messages()); n != notify.SendsPerMinute {
		t.Fatalf("%d notifications left the server, want %d", n, notify.SendsPerMinute)
	}
	if n := logStatuses(t, e, owner)[notifydomain.StatusFailed]; n != 1 {
		t.Fatalf("%d lines in the delivery log say what was not sent, want 1", n)
	}

	other, _ := e.Person(t, "mai")
	if _, err := e.Notify.Register(ctx, other, "", notify.DeviceInput{Provider: "webpush", Token: []byte(`{"endpoint":"https://push.test/2"}`)}); err != nil {
		t.Fatal(err)
	}
	if n, err := e.Notify.Test(ctx, other); err != nil || n != 1 {
		t.Fatalf("another account in the same minute: %d %v", n, err)
	}

	e.Clock.Advance(time.Minute)
	if n, err := e.Notify.Test(ctx, owner); err != nil || n != 1 {
		t.Fatalf("the next minute: %d %v", n, err)
	}
}

// A quiet-hours summary that comes when the account has used its minute is
// kept, and sent by the first tick after it.
func TestASummaryPastTheLimitIsKeptForTheNextTick(t *testing.T) {
	e, owner, _ := quietWithHeld(t, true)
	for range notify.SendsPerMinute {
		if _, err := e.Notify.Test(ctx, owner); err != nil {
			t.Fatal(err)
		}
	}
	summaries := func() (n int) {
		for _, m := range e.Push.Messages() {
			if m.Kind == notifydomain.KindSummary {
				n++
			}
		}
		return n
	}
	if err := e.Notify.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if n := summaries(); n != 0 {
		t.Fatalf("%d summaries went out past the limit", n)
	}
	e.Clock.Advance(time.Minute)
	if err := e.Notify.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if summaries() != 1 {
		t.Fatalf("%d summaries in the next minute, want 1", summaries())
	}
}
