package sharing_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// pagingStore returns the auto-sync rows after the (updated_at, id) cursor.
type pagingStore struct {
	sharing.Store
	rows []sharingdomain.Sent
}

func (s *pagingStore) ListSyncLanes(context.Context) ([]sharing.SyncLane, error) {
	return lanesOf(s.rows), nil
}

func laneOf(c sharingdomain.Sent) sharing.SyncLane {
	return sharing.SyncLane{Owner: c.Owner, HostID: c.HostID}
}

func lanesOf(rows []sharingdomain.Sent) []sharing.SyncLane {
	var out []sharing.SyncLane
	for _, r := range rows {
		if !slices.Contains(out, laneOf(r)) {
			out = append(out, laneOf(r))
		}
	}
	return out
}

func (s *pagingStore) ListAutoSync(_ context.Context, lane sharing.SyncLane, after time.Time, afterID string, limit int) ([]sharingdomain.Sent, error) {
	var out []sharingdomain.Sent
	for _, r := range s.rows {
		if laneOf(r) != lane {
			continue
		}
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

func (*failingArtifacts) Resolve(context.Context, library.Caller, string, string) (library.Reach, error) {
	return library.Reach{}, kernel.Unavailable("not used")
}

func (*failingArtifacts) SetPublished(context.Context, kernel.OwnerID, string, bool) error {
	return nil
}

func (*failingArtifacts) DeleteUncopied(context.Context, kernel.OwnerID, string) (bool, error) {
	return false, nil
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

func (a *failingArtifacts) NoteState(ctx context.Context, owner kernel.OwnerID, id string) (library.NoteState, error) {
	latest, err := a.LatestVersion(ctx, owner, id)
	return library.NoteState{Latest: latest}, err
}

func (a *failingArtifacts) Snapshot(context.Context, kernel.OwnerID, string, int) (library.Snapshot, error) {
	return library.Snapshot{}, kernel.Unavailable("not used")
}

func (a *failingArtifacts) CheckRead(context.Context, library.Actor, string) error {
	return kernel.Unavailable("not used")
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

// mutatingStore stores and lists rows the way the real store does: an
// update moves the row's UpdatedAt forward in place, so a cursor read after
// the update skips the rest of the page.
type mutatingStore struct {
	sharing.Store
	mu      sync.Mutex
	rows    []sharingdomain.Sent
	nextSeq int64
}

func (s *mutatingStore) ListSyncLanes(context.Context) ([]sharing.SyncLane, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return lanesOf(slices.DeleteFunc(slices.Clone(s.rows), func(r sharingdomain.Sent) bool { return r.Version >= 2 })), nil
}

func (s *mutatingStore) ListAutoSync(_ context.Context, lane sharing.SyncLane, after time.Time, afterID string, limit int) ([]sharingdomain.Sent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]sharingdomain.Sent, 0, limit)
	for _, r := range s.rows {
		if laneOf(r) != lane || r.Sync != sharingdomain.SyncAuto || r.Removed() || r.Version >= 2 {
			continue
		}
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

func (s *mutatingStore) InTx(_ context.Context, fn func(sharing.Repo) error) error { return fn(s) }

func (s *mutatingStore) HoldArtifact(context.Context, kernel.OwnerID, string) error { return nil }

func (s *mutatingStore) ArtifactDown(context.Context, kernel.OwnerID, string) (bool, error) {
	return false, nil
}

func (s *mutatingStore) AddTrace(context.Context, library.TraceLine) error { return nil }

func (s *mutatingStore) UpdateSent(_ context.Context, sent *sharingdomain.Sent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.rows {
		if s.rows[i].ID == sent.ID {
			s.rows[i] = *sent
			return nil
		}
	}
	return kernel.NotFound("sent copy %s", sent.ID)
}

func (s *mutatingStore) GetSent(_ context.Context, _ kernel.OwnerID, id string) (*sharingdomain.Sent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.rows {
		if r.ID == id {
			return &r, nil
		}
	}
	return nil, kernel.NotFound("sent copy %s", id)
}

func (s *mutatingStore) AppendEvent(_ context.Context, e *eventlogdomain.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextSeq++
	e.Seq = s.nextSeq
	return nil
}

func (s *mutatingStore) AppendEventForAll(ctx context.Context, e, _ eventlogdomain.Event) ([]eventlogdomain.Event, error) {
	err := s.AppendEvent(ctx, &e)
	return []eventlogdomain.Event{e}, err
}

// dueArtifacts has a newer published version for every copy.
type dueArtifacts struct{}

func (dueArtifacts) Resolve(context.Context, library.Caller, string, string) (library.Reach, error) {
	return library.Reach{}, kernel.Unavailable("not used")
}

func (dueArtifacts) SetPublished(context.Context, kernel.OwnerID, string, bool) error { return nil }

func (dueArtifacts) DeleteUncopied(context.Context, kernel.OwnerID, string) (bool, error) {
	return false, nil
}

func (dueArtifacts) LatestVersion(context.Context, kernel.OwnerID, string) (int, error) {
	return 2, nil
}

func (dueArtifacts) NoteState(context.Context, kernel.OwnerID, string) (library.NoteState, error) {
	return library.NoteState{Latest: 2}, nil
}

func (dueArtifacts) Snapshot(context.Context, kernel.OwnerID, string, int) (library.Snapshot, error) {
	return library.Snapshot{Version: 2, Title: "Plan"}, nil
}

func (dueArtifacts) CheckRead(context.Context, library.Actor, string) error {
	return kernel.Unavailable("not used")
}

func (dueArtifacts) AgentSnapshot(context.Context, library.Actor, string) (library.Snapshot, error) {
	return library.Snapshot{}, kernel.Unavailable("not used")
}

// After a full page is updated its rows have new UpdatedAt values; the next
// page still starts after the cursor as it was listed, so no due copy is
// skipped.
func TestAutoSyncCursorIsTakenBeforeUpdates(t *testing.T) {
	base := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	const total = 501 // one more than the page size
	rows := make([]sharingdomain.Sent, 0, total)
	for i := range total {
		rows = append(rows, sharingdomain.Sent{
			ID: fmt.Sprintf("sc_%04d", i), Owner: "o1", ArtifactID: fmt.Sprintf("t_%04d", i), Version: 1,
			Sync: sharingdomain.SyncAuto, UpdatedAt: base.Add(time.Duration(i) * time.Second),
		})
	}
	store := &mutatingStore{rows: rows}
	svc := sharing.NewService(sharing.Deps{
		Store:     store,
		Artifacts: dueArtifacts{},
		Clock:     kernel.NewFakeClock(base.Add(24 * time.Hour)),
		Publisher: eventlog.NewBus(0),
		Log:       slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	n, err := svc.SyncDue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != total {
		t.Fatalf("updated %d copies, want all %d", n, total)
	}
	for i := range store.rows {
		if store.rows[i].Version != 2 {
			t.Fatalf("copy %s stayed at version %d", store.rows[i].ID, store.rows[i].Version)
		}
	}
	if n, err := svc.SyncDue(context.Background()); err != nil || n != 0 {
		t.Fatalf("second pass updated %d copies (%v), want none", n, err)
	}
}
