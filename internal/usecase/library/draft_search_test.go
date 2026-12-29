package library_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// draftReads watches how a search reads the drafts' texts. each runs before a read.
type draftReads struct {
	library.Store
	each        func(kernel.OwnerID)
	mu          sync.Mutex
	reads, most int
}

func (s *draftReads) ListNewDraftTexts(ctx context.Context, owner kernel.OwnerID, after string, limit int) ([]library.Draft, error) {
	if s.each != nil {
		s.each(owner)
	}
	ds, err := s.Store.ListNewDraftTexts(ctx, owner, after, limit)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reads, s.most = s.reads+1, max(s.most, len(ds))
	return ds, err
}

func (f *fixture) manyDrafts(t *testing.T, n int) {
	t.Helper()
	for i := range n {
		body := "plain"
		if i%2 == 0 {
			body = "harbour"
		}
		_, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Title: fmt.Sprint("Draft ", i), Body: body})
		mustOK(t, err)
	}
}

func TestADraftSearchHoldsAFewTextsAtOnce(t *testing.T) {
	f := setup(t)
	f.manyDrafts(t, 50)
	s := &draftReads{Store: f.Store.Library()}
	got, err := f.libraryOn(s).FindDrafts(ctx, f.owner, "harb")
	mustOK(t, err)
	if len(got.Drafts) != 25 || !got.Searched {
		t.Errorf("found %d drafts, want 25", len(got.Drafts))
	}
	if s.most > 10 {
		t.Errorf("a search held %d texts at once", s.most)
	}
}

// A search nobody waits for any more stops.
func TestADraftSearchEndsWithItsCaller(t *testing.T) {
	f := setup(t)
	f.manyDrafts(t, 30)
	gone, leave := context.WithCancel(ctx)
	defer leave()
	s := &draftReads{Store: f.Store.Library()}
	// The caller leaves during the second read; that read still answers.
	s.each = func(kernel.OwnerID) {
		if s.reads == 1 {
			leave()
		}
	}
	_, err := f.libraryOn(stubborn{s}).FindDrafts(gone, f.owner, "harb")
	if !errors.Is(err, context.Canceled) || s.reads != 2 {
		t.Errorf("after the caller left: %v, %d reads, want 2", err, s.reads)
	}
}

// stubborn answers also after its caller left.
type stubborn struct{ library.Store }

func (s stubborn) ListNewDraftTexts(ctx context.Context, owner kernel.OwnerID, after string, limit int) ([]library.Draft, error) {
	return s.Store.ListNewDraftTexts(context.WithoutCancel(ctx), owner, after, limit)
}

// One account searches its drafts once at a time; another's search goes on,
// and one that waits can leave.
func TestDraftSearchesOfAnAccountTakeTurns(t *testing.T) {
	f := setup(t)
	f.manyDrafts(t, 3)
	reading, goOn := make(chan struct{}, 9), make(chan struct{})
	var once atomic.Bool
	s := &draftReads{Store: f.Store.Library(), each: func(o kernel.OwnerID) {
		if o != f.owner {
			return
		}
		reading <- struct{}{}
		if once.CompareAndSwap(false, true) {
			<-goOn
		}
	}}
	lib := f.libraryOn(s)
	first := make(chan error, 1)
	go func() {
		_, err := lib.FindDrafts(ctx, f.owner, "harb")
		first <- err
	}()
	<-reading
	_, err := lib.FindDrafts(ctx, "o_someone_else", "harb")
	mustOK(t, err)
	gone, leave := context.WithCancel(ctx)
	leave()
	if _, err := lib.FindDrafts(gone, f.owner, "harb"); !errors.Is(err, context.Canceled) {
		t.Errorf("a second search that left: %v", err)
	}
	if len(reading) != 0 {
		t.Error("a second search read the drafts beside the first")
	}
	close(goOn)
	mustOK(t, <-first)
	_, err = lib.FindDrafts(ctx, f.owner, "harb")
	mustOK(t, err)
}
