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
		_, publishErr = lib.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID})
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

// Of two editors open on one draft, the one that saves second without having
// seen the first save is refused, and the first one's text stays.
func TestSaveDraftRefusesAnOlderRevision(t *testing.T) {
	f := setup(t)
	save := func(in library.DraftInput, from int64) (library.DraftOutput, error) {
		in.Revision = &from
		return f.Library.SaveDraft(ctx, f.owner, in)
	}
	opened, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Title: "Plan", Body: "v1"})
	mustOK(t, err)
	first, err := save(library.DraftInput{ID: opened.ID, Title: "Plan", Body: "from tab one"}, opened.Revision)
	mustOK(t, err)
	if _, err := save(library.DraftInput{ID: opened.ID, Title: "Plan", Body: "from tab two"}, opened.Revision); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("save from an older revision: %v, want conflict", err)
	}
	got, err := f.Library.Draft(ctx, f.owner, opened.ID)
	mustOK(t, err)
	if got.Body != "from tab one" || got.Revision != first.Revision {
		t.Fatalf("draft %+v, want tab one's at revision %d", got, first.Revision)
	}
	if _, err := save(library.DraftInput{ID: opened.ID, Title: "Plan", Body: "after seeing it"}, first.Revision); err != nil {
		t.Fatalf("save from the newest revision: %v", err)
	}
}

// Two editors opened on a published canvas with no draft yet: the second to
// save finds the first one's draft and is refused.
func TestSaveDraftRefusesASecondFirstSave(t *testing.T) {
	f := setup(t)
	d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Title: "Plan", Body: "v1"})
	mustOK(t, err)
	pub, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID})
	mustOK(t, err)
	none := int64(0)
	in := library.DraftInput{ArtifactID: pub.ArtifactID, Title: "Plan", Body: "tab one", Revision: &none}
	_, err = f.Library.SaveDraft(ctx, f.owner, in)
	mustOK(t, err)
	in.Body = "tab two"
	if _, err := f.Library.SaveDraft(ctx, f.owner, in); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("second first save: %v, want conflict", err)
	}
}

// Setting another app's text aside needs room for one more draft; without
// it the save is refused, and nothing is lost.
func TestSaveWithoutARevisionNeedsRoomForTheOtherText(t *testing.T) {
	f := setup(t)
	var first library.DraftOutput
	for i := range library.MaxDrafts {
		d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Title: "Plan", Body: "from the browser", ClientID: "browser"})
		mustOK(t, err)
		if i == 0 {
			first = d
		}
	}
	save := func(body string) error {
		_, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ID: first.ID, Title: "Plan", Body: body, ClientID: "phone"})
		return err
	}
	if err := save("from the phone"); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("save: %v, want conflict", err)
	}
	mustOK(t, save("from the browser"))
	got, err := f.Library.Draft(ctx, f.owner, first.ID)
	mustOK(t, err)
	if got.Body != "from the browser" {
		t.Fatalf("draft %+v", got)
	}
}
