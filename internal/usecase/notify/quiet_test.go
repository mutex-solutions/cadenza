package notify_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// quietWithHeld starts an environment whose quiet hours hold two
// notifications, then moves the clock past them.
func quietWithHeld(t *testing.T, withDevice bool) (*testkit.Env, kernel.OwnerID, library.Actor) {
	t.Helper()
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	_, a := e.Session(t, e.Machine(t, "vm-03"), "s1")
	if withDevice {
		if _, err := e.Notify.Register(ctx, owner, "", notify.DeviceInput{Provider: "webpush",
			Token: json.RawMessage(`{"endpoint":"https://push.test/1"}`), Name: "Laptop"}); err != nil {
			t.Fatal(err)
		}
	}
	set := notifydomain.DefaultPreferences()
	set.Quiet = notifydomain.QuietHours{On: true, Start: "08:00", End: "10:00", TimeZone: "UTC"}
	if _, err := e.Notify.SaveSettings(ctx, owner, set); err != nil {
		t.Fatal(err)
	}
	sub := e.Bus.Subscribe(20)
	for i, text := range []string{"one?", "two?"} {
		if _, err := e.Library.Ask(ctx, a, library.AskInput{Title: "T", Text: text, RetryID: "q" + string(rune('1'+i))}); err != nil {
			t.Fatal(err)
		}
	}
	drain(t, e, sub)
	sub.Close()
	e.Clock.Advance(time.Hour)
	return e, owner, a
}

func quietService(repo notifydomain.Repo, sender notify.Sender, clock kernel.Clock) *notify.Service {
	deps := notify.Deps{Repo: repo, Counter: zeroCounter{}, Clock: clock, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	if sender != nil {
		deps.Senders = []notify.Sender{sender}
	}
	return notify.NewService(deps)
}

// With no active device, quiet hours end as a successful no-op: the held
// rows clear instead of sticking forever.
func TestQuietHoursNoDeviceReleasesHeld(t *testing.T) {
	e, owner, _ := quietWithHeld(t, false)
	if err := e.Notify.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	statuses := logStatuses(t, e, owner)
	if statuses[notifydomain.StatusHeld] != 0 || statuses[notifydomain.StatusSummarized] != 2 {
		t.Fatalf("held notifications with no device were not released: %+v", statuses)
	}
	if len(e.Push.Messages()) != 0 {
		t.Fatal("a summary was sent with no device")
	}
	if err := e.Notify.Tick(ctx); err != nil {
		t.Fatal(err)
	}
}

// failingNotificationRepo fails CreateNotification after the provider
// accepted the message.
type failingNotificationRepo struct {
	notifydomain.Repo
	fail bool
	err  error
}

func (r *failingNotificationRepo) CreateNotification(ctx context.Context, e *notifydomain.Entry) error {
	if r.fail {
		r.fail = false
		return r.err
	}
	return r.Repo.CreateNotification(ctx, e)
}

// The provider delivered the summary but recording it failed: the held rows
// must still clear so the next tick does not send a second summary.
func TestQuietHoursBookkeepingFailureAfterDeliveryDoesNotResend(t *testing.T) {
	boom := errors.New("notification log unavailable")
	for _, c := range []struct {
		name  string
		build func(*testkit.Env, kernel.OwnerID) notifydomain.Repo
	}{
		{"device update", func(e *testkit.Env, owner kernel.OwnerID) notifydomain.Repo {
			devices, err := e.Notify.Devices(ctx, owner)
			if err != nil || len(devices.Devices) != 1 {
				t.Fatalf("devices %+v %v", devices, err)
			}
			return failingDeviceRepo{Repo: e.Store.Notify(), failID: devices.Devices[0].ID, err: boom}
		}},
		{"notification record", func(e *testkit.Env, _ kernel.OwnerID) notifydomain.Repo {
			return &failingNotificationRepo{Repo: e.Store.Notify(), fail: true, err: boom}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, owner, _ := quietWithHeld(t, true)
			sender := &tokenSender{}
			svc := quietService(c.build(e, owner), sender, e.Clock)
			if err := svc.Tick(ctx); !errors.Is(err, boom) {
				t.Fatalf("tick error %v, want the bookkeeping failure", err)
			}
			if got := sender.sent(); len(got) != 1 {
				t.Fatalf("summary delivered %d times, want once", len(got))
			}
			statuses := logStatuses(t, e, owner)
			if statuses[notifydomain.StatusHeld] != 0 || statuses[notifydomain.StatusSummarized] != 2 {
				t.Fatalf("held rows after a delivered summary: %+v", statuses)
			}
			if err := svc.Tick(ctx); err != nil {
				t.Fatal(err)
			}
			if got := sender.sent(); len(got) != 1 {
				t.Fatalf("a retry sent the summary again: %d sends", len(got))
			}
		})
	}
}

// failingFinishRepo fails the chosen call to FinishHeld, as a storage error
// after the summary was delivered would.
type failingFinishRepo struct {
	notifydomain.Repo
	calls  int
	failAt int
	err    error
}

func (r *failingFinishRepo) FinishHeld(ctx context.Context, owner kernel.OwnerID) (int, error) {
	r.calls++
	if r.calls == r.failAt {
		return 0, r.err
	}
	return r.Repo.FinishHeld(ctx, owner)
}

// The summary was delivered but marking it summarized failed: the next tick
// completes the claim without sending another summary.
func TestQuietHoursFinishFailureDoesNotResend(t *testing.T) {
	boom := errors.New("storage busy")
	e, owner, _ := quietWithHeld(t, true)
	sender := &tokenSender{}
	repo := &failingFinishRepo{Repo: e.Store.Notify(), failAt: 2, err: boom}
	svc := quietService(repo, sender, e.Clock)
	if err := svc.Tick(ctx); !errors.Is(err, boom) {
		t.Fatalf("tick error %v, want the finish failure", err)
	}
	if got := sender.sent(); len(got) != 1 {
		t.Fatalf("summary delivered %d times, want once", len(got))
	}
	if err := svc.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if got := sender.sent(); len(got) != 1 {
		t.Fatalf("the retry sent the summary again: %d sends", len(got))
	}
	statuses := logStatuses(t, e, owner)
	if statuses[notifydomain.StatusHeld] != 0 || statuses[notifydomain.StatusSummarized] != 2 {
		t.Fatalf("held rows after the retry: %+v", statuses)
	}
}

// A provider outage logs at most one failed summary row per device each
// summaryFailureLogEvery, and the summary goes out once it recovers.
func TestQuietHoursOutageDoesNotRackUpFailedRows(t *testing.T) {
	e, owner, _ := quietWithHeld(t, true)
	boom := errors.New("push service down")
	e.Push.Fail = boom
	for range 3 {
		if err := e.Notify.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	statuses := logStatuses(t, e, owner)
	if statuses[notifydomain.StatusFailed] != 1 || statuses[notifydomain.StatusHeld] != 2 {
		t.Fatalf("an outage logged repeated failures: %+v", statuses)
	}
	e.Clock.Advance(16 * time.Minute)
	if err := e.Notify.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	statuses = logStatuses(t, e, owner)
	if statuses[notifydomain.StatusFailed] != 2 || statuses[notifydomain.StatusHeld] != 2 {
		t.Fatalf("after the window one more failure row: %+v", statuses)
	}
	e.Push.Fail = nil
	if err := e.Notify.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	statuses = logStatuses(t, e, owner)
	if statuses[notifydomain.StatusHeld] != 0 || statuses[notifydomain.StatusSummarized] != 2 || statuses[notifydomain.StatusSent] != 1 {
		t.Fatalf("the recovered summary did not go out: %+v", statuses)
	}
}

// failingCountRepo fails CountHeld for one owner.
type failingCountRepo struct {
	notifydomain.Repo
	owner kernel.OwnerID
	err   error
}

func (r failingCountRepo) CountHeld(ctx context.Context, owner kernel.OwnerID) (int, error) {
	if owner == r.owner {
		return 0, r.err
	}
	return r.Repo.CountHeld(ctx, owner)
}

// One owner whose summary keeps failing does not starve the next owner.
func TestQuietHoursOneFailingOwnerDoesNotStarveOthers(t *testing.T) {
	boom := errors.New("owner storage broken")
	e := testkit.New(t)
	owner, _ := e.Public(t)
	other, _ := e.Member(t, "other@example.com", account.RoleMember)
	base := e.Store.Notify()
	now := e.Clock.Now()
	for _, id := range []kernel.OwnerID{owner, other} {
		if err := base.CreateNotification(ctx, &notifydomain.Entry{ID: kernel.NewID("n"), Owner: id,
			Kind: notifydomain.KindQuestion, Status: notifydomain.StatusHeld, CreatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	failOwner, okOwner := owner, other
	if okOwner < failOwner {
		failOwner, okOwner = okOwner, failOwner
	}
	svc := quietService(failingCountRepo{Repo: base, owner: failOwner, err: boom}, nil, e.Clock)
	if err := svc.Tick(ctx); !errors.Is(err, boom) {
		t.Fatalf("tick error %v, want the failing owner's error", err)
	}
	if n, err := base.CountHeld(ctx, okOwner); err != nil || n != 0 {
		t.Fatalf("the later owner's held rows were starved: %d %v", n, err)
	}
	if n, err := base.CountHeld(ctx, failOwner); err != nil || n != 1 {
		t.Fatalf("the failing owner's rows should stay held: %d %v", n, err)
	}
}
