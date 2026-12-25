package sharing

import (
	"context"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Several copies of one original can reach one person: sent to their handle
// and to their email. The sender must not learn that these are one person,
// so each send makes a copy of its own, to update and take back. ListShared
// shows the person one of them; the rules here make their answer hold for
// all of them.

// sameOriginal reports whether o came from the same artifact with the same
// host key as c did. That key may change the content of either copy, so an
// answer to one is an answer to the other. A public page stands for itself:
// each has an address of its own. The sender is the caller's to
// check: ListReceived reads one sender's copies.
func (c *Copy) sameOriginal(o *Received) bool {
	return c.Audience == sharingdomain.AudiencePerson && !o.Recipient.Page && c.KeyID == o.KeyID && c.Origin.ArtifactID != "" && c.Origin.Source == o.Origin.Source && c.Origin.ArtifactID == o.Origin.ArtifactID
}

// others are the person's other copies of c's original that are not removed.
func others(ctx context.Context, r Repo, person kernel.OwnerID, c *Copy) ([]sharingdomain.Recipient, error) {
	rows, err := r.ListReceived(ctx, person, c.Owner)
	if err != nil {
		return nil, err
	}
	var out []sharingdomain.Recipient
	for i := range rows {
		if rows[i].Recipient.CopyID != c.ID && c.sameOriginal(&rows[i]) {
			out = append(out, rows[i].Recipient)
		}
	}
	return out, nil
}

// hasVersion reports whether the person already accepted another copy of c's
// original at this version or a newer one: c changes nothing they see.
func hasVersion(ctx context.Context, r Repo, person kernel.OwnerID, c *Copy) (bool, error) {
	rows, err := r.ListReceived(ctx, person, c.Owner)
	return slices.ContainsFunc(rows, func(o Received) bool {
		return o.Recipient.CopyID != c.ID && o.Recipient.State == sharingdomain.ShareAccepted &&
			o.Origin.Version >= c.Origin.Version && c.sameOriginal(&o)
	}), err
}

// answerAsBefore gives a request that has just arrived the answer the person
// last gave to another copy of the same original, so a second address can't
// ask again about what they declined.
func answerAsBefore(ctx context.Context, r Repo, c *Copy, rc *sharingdomain.Recipient, now time.Time) error {
	if rc.State != sharingdomain.ShareRequest {
		return nil
	}
	rows, err := others(ctx, r, rc.Person, c)
	if err != nil {
		return err
	}
	if d := sharingdomain.LastDecision(rows); d != "" {
		return rc.Decide(d, now)
	}
	return nil
}

// answerOthers gives the same answer to the person's other requests for the
// same original.
func answerOthers(ctx context.Context, r Repo, row *Shared, decision string, now time.Time) error {
	rows, err := others(ctx, r, row.Recipient.Person, &row.Copy)
	if err != nil {
		return err
	}
	for i := range rows {
		if rows[i].State != sharingdomain.ShareRequest {
			continue
		}
		if err := rows[i].Decide(decision, now); err != nil {
			return err
		}
		if err := r.UpdateRecipient(ctx, &rows[i]); err != nil {
			return err
		}
	}
	return nil
}

// removeOthers takes the person's other copies of the same original out of
// their library too.
func removeOthers(ctx context.Context, r Repo, row *Shared, now time.Time) error {
	rows, err := others(ctx, r, row.Recipient.Person, &row.Copy)
	if err != nil {
		return err
	}
	for i := range rows {
		if !rows[i].Visible() {
			continue
		}
		rows[i].Leave(now)
		if err := r.UpdateRecipient(ctx, &rows[i]); err != nil {
			return err
		}
	}
	return nil
}

// undoOthers takes the same answer back on the person's other copies of the
// same original; was is row as it was answered. A copy removed at another time
// was another removal, which stays.
func undoOthers(ctx context.Context, r Repo, row *Shared, was sharingdomain.Recipient, now time.Time) error {
	rows, err := others(ctx, r, row.Recipient.Person, &row.Copy)
	if err != nil {
		return err
	}
	for i := range rows {
		if rows[i].State != was.State || rows[i].Prev == "" {
			continue
		}
		if was.State == sharingdomain.ShareRemoved && !rows[i].UpdatedAt.Equal(was.UpdatedAt) {
			continue
		}
		if err := rows[i].Undo(now); err != nil {
			return err
		}
		if err := r.UpdateRecipient(ctx, &rows[i]); err != nil {
			return err
		}
	}
	return nil
}

// takeBack ends a copy and tells those who had accepted it, so a page that
// still shows it drops it; a pending request just disappears. Other copies
// of the same original stay as they are.
func (s *Service) takeBack(ctx context.Context, r Repo, rec *recorder, c *Copy, now time.Time) error {
	c.Remove(now)
	if err := r.RemoveCopy(ctx, c.ID, now); err != nil {
		return err
	}
	rcs, err := r.ListRecipients(ctx, c.ID)
	if err != nil {
		return err
	}
	for i := range rcs {
		if rcs[i].State != sharingdomain.ShareAccepted {
			continue
		}
		if err := rec.add(ctx, rcs[i].Person, sharingdomain.EventCopyTakenBack, "", c.ID, now); err != nil {
			return err
		}
	}
	return nil
}
