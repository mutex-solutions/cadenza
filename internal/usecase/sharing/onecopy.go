package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// One copy per person through a share host. Only the host knows that a
// handle and an email are one person, and the sender must not learn it: every
// send is answered alike and gets a copy of its own to update and take back.
// The person sees only the one sent or updated last.

// sameOriginal reports whether one host key made both copies from one
// artifact. That key may replace the content of either, so one can stand
// where the person accepted the other: the sender gains nothing by it.
func (c *Copy) sameOriginal(o *Copy) bool {
	return c.KeyID != "" && c.KeyID == o.KeyID && c.Origin.ArtifactID != "" &&
		c.Origin.Source == o.Origin.Source && c.Origin.ArtifactID == o.Origin.ArtifactID
}

// otherCopies are the person's other copies of c's original.
func (s *Service) otherCopies(ctx context.Context, r Repo, person kernel.OwnerID, c *Copy) ([]Shared, error) {
	if c.KeyID == "" {
		return nil, nil
	}
	rows, err := r.ListShared(ctx, person, c.Owner)
	if err != nil {
		return nil, err
	}
	var out []Shared
	for i := range rows {
		if rows[i].Copy.ID != c.ID && c.sameOriginal(&rows[i].Copy) {
			out = append(out, rows[i])
		}
	}
	return out, nil
}

// showOne leaves the person one copy of c's original: the latest of c and
// the ones they see.
func (s *Service) showOne(ctx context.Context, r Repo, c *Copy, rc *sharingdomain.Recipient, now time.Time) error {
	others, err := s.otherCopies(ctx, r, rc.Person, c)
	if err != nil {
		return err
	}
	for i := range others {
		o := &others[i]
		if !o.Recipient.Visible() {
			continue
		}
		latest, older := rc, &o.Recipient
		// An invite can bring a copy made before the one they already have.
		if o.Copy.UpdatedAt.After(c.UpdatedAt) {
			latest, older = older, latest
		}
		if err := takePlace(ctx, r, latest, older, now); err != nil {
			return err
		}
	}
	return nil
}

func takePlace(ctx context.Context, r Repo, latest, older *sharingdomain.Recipient, now time.Time) error {
	latest.TakePlace(older, now)
	if err := r.UpdateRecipient(ctx, latest); err != nil {
		return err
	}
	return r.UpdateRecipient(ctx, older)
}

// showUpdated shows an updated copy to those who see it or a copy that
// replaced it. One they declined or blocked stays hidden.
func (s *Service) showUpdated(ctx context.Context, r Repo, c *Copy, now time.Time) error {
	rcs, err := r.ListRecipients(ctx, c.ID)
	if err != nil {
		return err
	}
	for i := range rcs {
		if rcs[i].Visible() || rcs[i].State == sharingdomain.ShareReplaced {
			if err := s.showOne(ctx, r, c, &rcs[i], now); err != nil {
				return err
			}
		}
	}
	return nil
}

// takeBack ends a copy and tells those who had accepted it, so a page that
// still shows it drops it; a pending request just disappears. Another copy of
// the same original that it had replaced is shown again.
func (s *Service) takeBack(ctx context.Context, r Repo, rec *recorder, c *Copy, now time.Time) error {
	c.Remove(now)
	if err := r.UpdateCopy(ctx, c); err != nil {
		return err
	}
	rcs, err := r.ListRecipients(ctx, c.ID)
	if err != nil {
		return err
	}
	for i := range rcs {
		rc := &rcs[i]
		others, err := s.otherCopies(ctx, r, rc.Person, c)
		if err != nil {
			return err
		}
		accepted := rc.State == sharingdomain.ShareAccepted
		if rc.State == sharingdomain.ShareReplaced {
			// They may have opened it before it was replaced.
			live := visibleOf(others)
			accepted = live != nil && live.Recipient.State == sharingdomain.ShareAccepted
		} else if next := latestReplaced(others); next != nil && rc.Visible() {
			if err := takePlace(ctx, r, &next.Recipient, rc, now); err != nil {
				return err
			}
		}
		if !accepted {
			continue
		}
		if err := rec.add(ctx, rc.Person, sharingdomain.EventCopyTakenBack, "", c.ID, now); err != nil {
			return err
		}
	}
	return nil
}

func visibleOf(rows []Shared) *Shared {
	for i := range rows {
		if rows[i].Recipient.Visible() {
			return &rows[i]
		}
	}
	return nil
}

func latestReplaced(rows []Shared) *Shared {
	var out *Shared
	for i := range rows {
		x := &rows[i]
		if x.Recipient.State == sharingdomain.ShareReplaced && (out == nil || x.Copy.UpdatedAt.After(out.Copy.UpdatedAt)) {
			out = x
		}
	}
	return out
}

// standing is the copy the person sees in place of c when c was replaced,
// else c itself. It decides nothing about access: the caller checks that.
func (s *Service) standing(ctx context.Context, person kernel.OwnerID, c *Copy) (*Copy, error) {
	rc, err := s.d.Store.GetRecipient(ctx, c.ID, person)
	if kernel.Is(err, kernel.KindNotFound) || err == nil && rc.State != sharingdomain.ShareReplaced {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	others, err := s.otherCopies(ctx, s.d.Store, person, c)
	if err != nil {
		return nil, err
	}
	if live := visibleOf(others); live != nil {
		return &live.Copy, nil
	}
	return c, nil
}
