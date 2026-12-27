package notify_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
)

// pruneRepo records when old claims are cleared.
type pruneRepo struct {
	notifydomain.Repo
	befores []time.Time
	err     error
}

func (r *pruneRepo) PruneClaims(ctx context.Context, before time.Time) error {
	r.befores = append(r.befores, before)
	if r.err != nil {
		return r.err
	}
	return r.Repo.PruneClaims(ctx, before)
}

// The job runs each minute, but only the first run of an hour clears old claims.
func TestOldClaimsAreClearedOnceAnHour(t *testing.T) {
	e := testkit.New(t)
	start := time.Date(2026, 7, 1, 9, 30, 0, 0, time.UTC)
	clock := kernel.NewFakeClock(start)
	repo := &pruneRepo{Repo: e.Store.Notify()}
	svc := quietService(repo, nil, clock)
	for range 120 {
		noErr(t, svc.Tick(ctx))
		clock.Advance(time.Minute)
	}
	want := []time.Time{start.Add(30 * time.Minute), start.Add(90 * time.Minute)}
	if len(repo.befores) != len(want) {
		t.Fatalf("old claims cleared %d times in two hours, want %d", len(repo.befores), len(want))
	}
	for i, at := range want {
		if got := repo.befores[i]; !got.Equal(at.Add(-eventlogdomain.Retention)) {
			t.Errorf("clearing %d keeps claims from %v, want %v", i, got, at.Add(-eventlogdomain.Retention))
		}
	}
}

// A clearing that failed runs again at the next minute, not at the next hour.
func TestAFailedClearingOfOldClaimsRunsAgain(t *testing.T) {
	e := testkit.New(t)
	clock := kernel.NewFakeClock(time.Date(2026, 7, 1, 9, 59, 0, 0, time.UTC))
	boom := errors.New("storage busy")
	repo := &pruneRepo{Repo: e.Store.Notify(), err: boom}
	svc := quietService(repo, nil, clock)
	noErr(t, svc.Tick(ctx))
	clock.Advance(time.Minute)
	if err := svc.Tick(ctx); !errors.Is(err, boom) {
		t.Fatalf("tick error %v, want the storage error", err)
	}
	repo.err = nil
	for range 2 {
		clock.Advance(time.Minute)
		noErr(t, svc.Tick(ctx))
	}
	if len(repo.befores) != 2 {
		t.Fatalf("old claims cleared %d times, want the failed one and one more", len(repo.befores))
	}
}
