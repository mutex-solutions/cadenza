package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Keep up to date stops while other people can edit an artifact: what they
// write would reach public pages and sent copies unseen. Only the owner turns
// it on again (SetSync), page by page; it never comes back by itself.

// pauseSync stops Keep up to date for every public page and copy of the
// artifact, and tells the owner's apps. Whatever makes somebody able to edit
// calls it in the same transaction: giving with Can edit, a change to Can
// edit, and accepting a link with Can edit. Accepting an invitation doesn't,
// since giving it did, and the owner may have turned a page on since. The
// caller holds the accounts it needs already; the artifact's row is taken here
// if it wasn't.
func pauseSync(ctx context.Context, r Repo, rec *recorder, owner kernel.OwnerID, artifactID string, now time.Time) error {
	if err := r.HoldArtifact(ctx, owner, artifactID); err != nil {
		return err
	}
	sent, err := r.ListActiveSent(ctx, owner, artifactID)
	if err != nil {
		return err
	}
	if err := r.PauseSync(ctx, owner, artifactID); err != nil {
		return err
	}
	for i := range sent {
		c := &sent[i]
		if c.SyncPaused {
			continue
		}
		was := c.Sync
		c.PauseSync()
		if was != c.Sync {
			if err := traceSent(ctx, r, c, sentAct{syncOf(c), librarydomain.ByServer()}, now); err != nil {
				return err
			}
		}
		if err := rec.add(ctx, owner, sharingdomain.EventCopyChanged, artifactID, c.ID, now); err != nil {
			return err
		}
	}
	return nil
}

// bornPaused pauses a copy that is about to be recorded if others can edit its
// original. The caller holds the artifact's row, as pauseSync does, so no copy
// is made between the two.
func bornPaused(ctx context.Context, r Repo, sent *sharingdomain.Sent, now time.Time) error {
	others, err := r.OthersCanEdit(ctx, sent.Owner, sent.ArtifactID, now)
	if err == nil && others {
		sent.PauseSync()
	}
	return err
}

// pausedMeanwhile takes over a pause that reached sent's row while its source
// was asked.
func pausedMeanwhile(ctx context.Context, r Repo, sent *sharingdomain.Sent) error {
	if err := holdOriginal(ctx, r, sent.Owner, sent.ArtifactID); err != nil {
		return err
	}
	row, err := r.GetSent(ctx, sent.Owner, sent.ID)
	if err == nil && row.SyncPaused {
		sent.PauseSync()
	}
	return err
}

// mayResume refuses to turn Keep up to date on for a copy that was paused
// after the owner pressed: they did not know that others can edit now.
func mayResume(ctx context.Context, r Repo, sent *sharingdomain.Sent, knew bool) error {
	if err := holdOriginal(ctx, r, sent.Owner, sent.ArtifactID); err != nil {
		return err
	}
	if knew || sent.Sync != sharingdomain.SyncAuto {
		return nil
	}
	row, err := r.GetSent(ctx, sent.Owner, sent.ID)
	if err == nil && row.SyncPaused {
		return kernel.Conflict("somebody else can edit this now, so Keep up to date stopped").
			WithFix("turn it on again if what they write may appear there")
	}
	return err
}

// holdOriginal takes the artifact's row, if the artifact is still there: a
// copy can outlive it.
func holdOriginal(ctx context.Context, r Repo, owner kernel.OwnerID, artifactID string) error {
	if err := r.HoldArtifact(ctx, owner, artifactID); err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return err
	}
	return nil
}

// pausedNote tells an agent that asked for Keep up to date why it is off, ""
// when it isn't paused.
func pausedNote(asked, paused bool) string {
	if !asked || !paused {
		return ""
	}
	return "it is not kept up to date, because other people could edit this since: only your human can turn that on, in Share"
}
