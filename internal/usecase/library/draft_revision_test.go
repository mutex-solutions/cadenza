package library_test

import (
	"context"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// draftReadStore pauses publication after its outside read so a save can
// commit before publication locks the draft. The clock does not advance, so
// the save and the initial draft have the same millisecond timestamp.
type draftReadStore struct {
	library.Store
	block chan struct{}
	done  chan struct{}
	once  sync.Once
}

func (s *draftReadStore) GetDraft(ctx context.Context, owner kernel.OwnerID, id string) (*library.Draft, error) {
	d, err := s.Store.GetDraft(ctx, owner, id)
	s.once.Do(func() {
		close(s.block)
		<-s.done
	})
	return d, err
}

// A save in the same millisecond as publication's read changes the draft's
// revision, so publication refuses instead of publishing stale text.
func TestPublishDraftDetectsSameMillisecondSave(t *testing.T) {
	f := setup(t)
	store := &draftReadStore{Store: f.Store.Library(), block: make(chan struct{}), done: make(chan struct{})}
	lib := library.NewService(library.Deps{
		Store: store, Files: f.Files, Templates: f.Catalog, Renderer: testkit.Markdown{},
		Clock: f.Clock, Publisher: f.Bus, Permissions: f.Permission, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL,
	})
	d, err := lib.SaveDraft(ctx, f.owner, library.DraftInput{Title: "v1", Body: "one"})
	mustOK(t, err)
	var publishErr, saveErr error
	var wg sync.WaitGroup
	published := make(chan struct{})
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, publishErr = lib.PublishDraft(ctx, f.owner, d.ID)
		close(published)
	}()
	<-store.block
	_, saveErr = lib.SaveDraft(ctx, f.owner, library.DraftInput{ID: d.ID, Title: "v2", Body: "two"})
	close(store.done)
	<-published
	wg.Wait()
	if saveErr != nil {
		t.Fatalf("save: %v", saveErr)
	}
	if !kernel.Is(publishErr, kernel.KindConflict) {
		t.Fatalf("publish after same-ms save: %v, want conflict", publishErr)
	}
	got, err := lib.Draft(ctx, f.owner, d.ID)
	mustOK(t, err)
	if got.Title != "v2" || got.Body != "two" {
		t.Fatalf("saved draft changed or vanished: %+v", got)
	}
}
