// First-share fixtures belong to separate accounts, not the measured library.

package dataset

import (
	"context"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// FirstShare is a signed-in owner and a canvas with thirty published versions.
type FirstShare struct{ Token, ArtifactID string }

// FirstShares prepares the run's private database, never the cached seed.
func FirstShares(ctx context.Context, st Store, n int) ([]FirstShare, error) {
	s := wire(st)
	s.clock.Advance(time.Since(start))
	out := make([]FirstShare, n)
	for i := range out {
		a, err := s.account.Create(ctx, account.NewAccount{Email: fmt.Sprintf("publisher-%d@bench.invalid", i)})
		if err != nil {
			return nil, err
		}
		grant, err := s.signin.Open(ctx, access.Client{}, a.ID, access.MethodEmail)
		if err != nil {
			return nil, err
		}
		var published library.PublishOutput
		for version := range 30 {
			draft, err := s.library.SaveDraft(ctx, a.ID, library.DraftInput{ArtifactID: published.ArtifactID, BaseVersion: published.Version,
				Title: "Release plan", Body: fmt.Sprintf("# Week %d\n\nCheck the changes, then send the update to the team.", version+1)})
			if err != nil {
				return nil, err
			}
			published, err = s.library.PublishDraft(ctx, a.ID, library.PublishDraftInput{ID: draft.ID, Revision: draft.Revision, BaseVersion: published.Version})
			if err != nil {
				return nil, err
			}
		}
		out[i] = FirstShare{grant.Token, published.ArtifactID}
	}
	return out, nil
}
