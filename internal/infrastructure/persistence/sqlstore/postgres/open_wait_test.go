package postgres

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// fakeClock moves only when the wait sleeps.
type fakeClock struct {
	now    time.Time
	sleeps []time.Duration
}

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) Sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.sleeps = append(c.sleeps, d)
	c.now = c.now.Add(d)
	return nil
}

// A restart right after a crash finds the dead server's session still
// holding the lock; once Postgres ends it, the open succeeds by itself.
func TestOpenWaitsForAHeldWriterLock(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1000, 0)}
	var logs bytes.Buffer
	w := WriterWait{For: 3 * time.Minute, Every: 10 * time.Second, Log: slog.New(slog.NewTextHandler(&logs, nil))}
	tries := 0
	got, err := waitForWriter(context.Background(), w, clock.Now, clock.Sleep, func(context.Context) (string, error) {
		tries++
		if tries < 4 {
			return "", sqlstore.OtherWriterHeldBy("backend pid 42, client 10.0.0.9", 42)
		}
		return "store", nil
	})
	if err != nil || got != "store" {
		t.Fatalf("open = %q, %v", got, err)
	}
	if tries != 4 || len(clock.sleeps) != 3 {
		t.Fatalf("tried %d times with %d waits, want 4 and 3", tries, len(clock.sleeps))
	}
	if !strings.Contains(logs.String(), "backend pid 42") {
		t.Fatalf("the wait does not log who holds the lock: %s", logs.String())
	}
}

// The wait is bounded: a lock still held when it ends is refused, naming the
// holder and the last-resort command.
func TestOpenGivesUpOnAHeldWriterLock(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1000, 0)}
	w := WriterWait{For: 25 * time.Second, Every: 10 * time.Second}
	tries := 0
	_, err := waitForWriter(context.Background(), w, clock.Now, clock.Sleep, func(context.Context) (int, error) {
		tries++
		return 0, sqlstore.OtherWriterHeldBy("backend pid 42", 42)
	})
	if !errors.Is(err, sqlstore.ErrOtherWriter) || !strings.Contains(err.Error(), "only one may run at a time") ||
		!strings.Contains(err.Error(), "pg_terminate_backend(42)") {
		t.Fatalf("error = %v", err)
	}
	if tries != 4 {
		t.Fatalf("tried %d times, want 4 (at 0, 10, 20 and 25 seconds)", tries)
	}
	if last := clock.sleeps[len(clock.sleeps)-1]; last != 5*time.Second {
		t.Fatalf("the last wait is %v, want only what is left of the bound", last)
	}
}

// Other failures (a wrong password, an unreachable host) are not waited on,
// and a zero wait refuses at once.
func TestOpenDoesNotWaitForOtherFailures(t *testing.T) {
	clock := &fakeClock{now: time.Unix(1000, 0)}
	cases := map[string]struct {
		w   WriterWait
		err error
	}{
		"other failure": {WriterWait{For: time.Minute, Every: time.Second}, errors.New("password authentication failed")},
		"no wait":       {WriterWait{}, sqlstore.OtherWriterError()},
	}
	for name, c := range cases {
		tries := 0
		_, err := waitForWriter(context.Background(), c.w, clock.Now, clock.Sleep, func(context.Context) (int, error) {
			tries++
			return 0, c.err
		})
		if !errors.Is(err, c.err) || tries != 1 {
			t.Errorf("%s: tried %d times, error %v", name, tries, err)
		}
	}
	if len(clock.sleeps) != 0 {
		t.Fatalf("waited %v", clock.sleeps)
	}
}

// Shutting down during the wait stops it.
func TestOpenWaitStopsWithTheContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	clock := &fakeClock{now: time.Unix(1000, 0)}
	_, err := waitForWriter(ctx, WriterWait{For: time.Minute, Every: time.Second}, clock.Now, clock.Sleep,
		func(context.Context) (int, error) { return 0, sqlstore.OtherWriterError() })
	if !errors.Is(err, context.Canceled) || !errors.Is(err, sqlstore.ErrOtherWriter) {
		t.Fatalf("error = %v", err)
	}
}

func TestWriterHolderDescribesTheSession(t *testing.T) {
	now := time.Unix(10_000, 0)
	h := writerHolder{PID: 7, Application: "cadenza-server", Client: "10.0.0.9", State: "idle", Now: now}
	h.Changed.Time, h.Changed.Valid = now.Add(-90*time.Second), true
	h.Started.Time, h.Started.Valid = now.Add(-time.Hour), true
	want := "backend pid 7, application cadenza-server, client 10.0.0.9, state idle for 1m30s, connected 1h0m0s ago"
	if got := h.String(); got != want {
		t.Fatalf("holder = %q, want %q", got, want)
	}
	if got := (writerHolder{PID: 7}).String(); got != "backend pid 7" {
		t.Fatalf("holder another role cannot see = %q", got)
	}
}
