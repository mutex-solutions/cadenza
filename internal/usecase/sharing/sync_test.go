package sharing_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// pagingStore returns the auto-sync rows after the (updated_at, id) cursor.
type pagingStore struct {
	sharing.Store
	rows []sharingdomain.Sent
}

func (s *pagingStore) ListAutoSync(_ context.Context, after time.Time, afterID string, limit int) ([]sharingdomain.Sent, error) {
	var out []sharingdomain.Sent
	for _, r := range s.rows {
		if afterID != "" && (r.UpdatedAt.Before(after) || (r.UpdatedAt.Equal(after) && r.ID <= afterID)) {
			continue
		}
		out = append(out, r)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

// failingArtifacts fails LatestVersion for the chosen copies and records
// every copy SyncDue looked at.
type failingArtifacts struct {
	mu     sync.Mutex
	fail   map[string]bool
	latest map[string]int
	order  []string
}

func (a *failingArtifacts) LatestVersion(_ context.Context, _ kernel.OwnerID, id string) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.order = append(a.order, id)
	if a.fail[id] {
		return 0, kernel.Unavailable("original is unreachable")
	}
	return a.latest[id], nil
}

func (a *failingArtifacts) Snapshot(context.Context, kernel.OwnerID, string) (library.Snapshot, error) {
	return library.Snapshot{}, kernel.Unavailable("not used")
}

func (a *failingArtifacts) AgentSnapshot(context.Context, library.Actor, string) (library.Snapshot, error) {
	return library.Snapshot{}, kernel.Unavailable("not used")
}

// More than one batch of due copies, with the first batch failing, must not
// starve the copy after it.
func TestAutoSyncPagesPastFailuresAndBeyondOneBatch(t *testing.T) {
	base := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	const total = 501
	rows := make([]sharingdomain.Sent, 0, total)
	fail := map[string]bool{}
	latest := map[string]int{}
	for i := range total {
		id := fmt.Sprintf("t_%04d", i)
		rows = append(rows, sharingdomain.Sent{
			ID: fmt.Sprintf("sc_%04d", i), Owner: "o1", ArtifactID: id, Version: 1, Sync: sharingdomain.SyncAuto,
			UpdatedAt: base.Add(time.Duration(i) * time.Second),
		})
		if i < total-1 {
			fail[id] = true
		} else {
			latest[id] = 1 // in step: not due
		}
	}
	art := &failingArtifacts{fail: fail, latest: latest}
	svc := sharing.NewService(sharing.Deps{
		Store:     &pagingStore{rows: rows},
		Artifacts: art,
		Clock:     kernel.NewFakeClock(base),
		Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if _, err := svc.SyncDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(art.order) != total {
		t.Fatalf("looked at %d copies, want %d", len(art.order), total)
	}
	if art.order[len(art.order)-1] != rows[total-1].ArtifactID {
		t.Fatalf("the copy past the first batch was starved: last lookup %s", art.order[len(art.order)-1])
	}
}
