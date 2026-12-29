package library

import (
	"context"
	"slices"
	"sync"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
)

// draftTexts is how many drafts a search holds at once: each may be as long as
// the longest canvas.
const draftTexts = 10

// draftsWith are the new canvases whose title or text has every word. No index
// holds them, so it reads them all: a few at a time, for one search of an
// account after the other, and no further once the caller has gone.
func (s *Service) draftsWith(ctx context.Context, owner kernel.OwnerID, words []string) (map[string]bool, error) {
	if len(words) == 0 {
		return nil, nil
	}
	done, err := s.draftSearches.turn(ctx, owner)
	if err != nil {
		return nil, err
	}
	defer done()
	found := map[string]bool{}
	for after := ""; ; {
		ds, err := s.store.ListNewDraftTexts(ctx, owner, after, draftTexts)
		if err != nil {
			return nil, err
		}
		for _, d := range ds {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			index := searchtext.Index(d.Title + "\n" + d.Body)
			found[d.ID] = !slices.ContainsFunc(words, func(w string) bool { return !searchtext.Has(index, w) })
			after = d.ID
		}
		if len(ds) < draftTexts {
			return found, nil
		}
	}
}

// turns lets one piece of work of an account run at a time. Its zero value is
// ready to use.
type turns struct {
	mu   sync.Mutex
	busy map[kernel.OwnerID]chan struct{} // closed when the turn is over
}

// turn waits for the account's turn, or until ctx ends. The caller calls done.
func (t *turns) turn(ctx context.Context, owner kernel.OwnerID) (done func(), err error) {
	for {
		t.mu.Lock()
		before, taken := t.busy[owner]
		if !taken {
			mine := make(chan struct{})
			if t.busy == nil {
				t.busy = map[kernel.OwnerID]chan struct{}{}
			}
			t.busy[owner] = mine
			t.mu.Unlock()
			return func() {
				t.mu.Lock()
				defer t.mu.Unlock()
				delete(t.busy, owner)
				close(mine)
			}, nil
		}
		t.mu.Unlock()
		select {
		case <-before:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}
