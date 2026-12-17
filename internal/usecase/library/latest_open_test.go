package library_test

import (
	"context"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// staleLatestStore reports a stale LatestOpenThread once, as if another
// session adopted the thread between that read and the row lock.
type staleLatestStore struct {
	library.Store
	mu    sync.Mutex
	stale *library.Thread
	used  bool
}

func (s *staleLatestStore) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return s.Store.InTx(ctx, func(r library.Repo) error { return fn(&staleLatestRepo{Repo: r, s: s}) })
}

type staleLatestRepo struct {
	library.Repo
	s *staleLatestStore
}

func (r *staleLatestRepo) LatestOpenThread(ctx context.Context, owner kernel.OwnerID, sessionID string) (*library.Thread, error) {
	r.s.mu.Lock()
	if !r.s.used {
		r.s.used = true
		stale := *r.s.stale
		r.s.mu.Unlock()
		return &stale, nil
	}
	r.s.mu.Unlock()
	return r.Repo.LatestOpenThread(ctx, owner, sessionID)
}

// A session whose latest open thread was adopted between the read and the
// lock must not take it back: it starts a new thread instead.
func TestLatestOpenDoesNotStealAdoptedThread(t *testing.T) {
	f := setup(t)
	first, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "first", RetryID: "r1",
		Attachments: []library.AttachmentInput{f.progress(t)}})
	if err != nil {
		t.Fatal(err)
	}
	stale, err := f.Store.Library().GetThread(ctx, f.owner, first.ThreadID)
	if err != nil {
		t.Fatal(err)
	}
	_, other := f.Session(t, f.mk, "session-2")
	f.Clock.Advance(library.AdoptAfterIdle)
	if _, err := f.Library.Show(ctx, other, library.ShowInput{Title: "second", ThreadID: first.ThreadID, RetryID: "r2",
		Attachments: []library.AttachmentInput{f.progress(t)}}); err != nil {
		t.Fatal(err)
	}
	store := &staleLatestStore{Store: f.Store.Library(), stale: stale}
	lib := library.NewService(library.Deps{
		Store: store, Files: f.Files, Templates: f.Catalog, Renderer: testkit.Markdown{},
		Clock: f.Clock, Publisher: f.Bus, Permissions: f.Permission, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL,
	})
	next, err := lib.Show(ctx, f.a, library.ShowInput{Title: "new task", RetryID: "r3",
		Attachments: []library.AttachmentInput{f.progress(t)}})
	if err != nil {
		t.Fatal(err)
	}
	if next.ThreadID == first.ThreadID {
		t.Fatal("the old session took its adopted thread back")
	}
	got, err := f.Store.Library().GetThread(ctx, f.owner, first.ThreadID)
	if err != nil {
		t.Fatal(err)
	}
	if got.SessionID != other.SessionID || got.NextSeq != 3 {
		t.Fatalf("adopted thread changed: %+v", got)
	}
}
