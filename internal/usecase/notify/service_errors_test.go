package notify_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// A summary that could not be sent stays held and goes out on a later tick.
func TestQuietHoursSummaryIsKeptWhenSendingFails(t *testing.T) {
	e, owner, a := setup(t)
	set := notifydomain.DefaultPreferences()
	set.Quiet = notifydomain.QuietHours{On: true, Start: "08:00", End: "10:00", TimeZone: "UTC"} // the clock starts at 09:00 UTC
	if _, err := e.Notify.SaveSettings(ctx, owner, set); err != nil {
		t.Fatal(err)
	}
	sub := e.Bus.Subscribe(20)
	defer sub.Close()
	for i, text := range []string{"one?", "two?"} {
		if _, err := e.Library.Ask(ctx, a, library.AskInput{Title: "T", Text: text, RetryID: "q" + string(rune('1'+i))}); err != nil {
			t.Fatal(err)
		}
	}
	drain(t, e, sub)
	e.Clock.Advance(time.Hour)
	e.Push.Fail = errors.New("push service down")
	if err := e.Notify.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	statuses := logStatuses(t, e, owner)
	if statuses[notifydomain.StatusHeld] != 2 || statuses[notifydomain.StatusSummarized] != 0 {
		t.Fatalf("a failed summary released the held notifications: %+v", statuses)
	}
	if len(e.Push.Messages()) != 0 {
		t.Fatal("the failed summary was recorded as sent")
	}
	e.Push.Fail = nil
	if err := e.Notify.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	msgs := e.Push.Messages()
	if len(msgs) != 1 || msgs[0].Kind != notifydomain.KindSummary {
		t.Fatalf("the summary was not retried: %+v", msgs)
	}
	statuses = logStatuses(t, e, owner)
	if statuses[notifydomain.StatusHeld] != 0 || statuses[notifydomain.StatusSummarized] < 2 {
		t.Fatalf("the summary released the held notifications: %+v", statuses)
	}
}

func logStatuses(t *testing.T, e *testkit.Env, owner kernel.OwnerID) map[string]int {
	t.Helper()
	log, err := e.Notify.Log(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for _, it := range log.Items {
		out[it.Status]++
	}
	return out
}

// failingDeviceRepo makes MarkDeviceReached fail for one device, as a storage
// error for one device would in production.
type failingDeviceRepo struct {
	notifydomain.Repo
	failID string
	err    error
}

func (r failingDeviceRepo) MarkDeviceReached(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) error {
	if id == r.failID {
		return r.err
	}
	return r.Repo.MarkDeviceReached(ctx, owner, id, at)
}

// tokenSender records which device tokens it was asked to send to.
type tokenSender struct {
	mu     sync.Mutex
	tokens []string
}

func (s *tokenSender) Provider() string { return notify.ProviderWebPush }

func (s *tokenSender) Send(_ context.Context, token json.RawMessage, _ notify.Message) (notify.Result, error) {
	var t struct {
		Endpoint string `json:"endpoint"`
	}
	_ = json.Unmarshal(token, &t)
	s.mu.Lock()
	s.tokens = append(s.tokens, t.Endpoint)
	s.mu.Unlock()
	return notify.Result{}, nil
}

func (s *tokenSender) sent() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.tokens...)
}

type zeroCounter struct{}

func (zeroCounter) NeedsYou(context.Context, kernel.OwnerID) (int, error) { return 0, nil }

// One device failing does not stop the other devices from getting the
// notification; the error is still reported.
func TestSendAllContinuesPastDeviceErrors(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	base := e.Store.Notify()
	now := e.Clock.Now()
	for i, d := range []*notifydomain.Device{
		{ID: "d_bad", Owner: owner, Provider: notify.ProviderWebPush, Token: json.RawMessage(`{"endpoint":"bad"}`), Name: "bad", CreatedAt: now, LastOKAt: now},
		{ID: "d_good", Owner: owner, Provider: notify.ProviderWebPush, Token: json.RawMessage(`{"endpoint":"good"}`), Name: "good", CreatedAt: now.Add(time.Second), LastOKAt: now},
	} {
		if err := base.CreateDevice(ctx, d); err != nil {
			t.Fatalf("device %d: %v", i, err)
		}
	}
	boom := errors.New("device update failed")
	sender := &tokenSender{}
	svc := notify.NewService(notify.Deps{
		Repo:    failingDeviceRepo{Repo: base, failID: "d_bad", err: boom},
		Senders: []notify.Sender{sender},
		Counter: zeroCounter{},
		Clock:   e.Clock,
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	n, err := svc.Test(ctx, owner)
	if n != 1 || !errors.Is(err, boom) {
		t.Fatalf("send all: %d %v", n, err)
	}
	if got := sender.sent(); len(got) != 2 || !slices.Contains(got, "bad") || !slices.Contains(got, "good") {
		t.Fatalf("devices reached: %v", got)
	}
}
