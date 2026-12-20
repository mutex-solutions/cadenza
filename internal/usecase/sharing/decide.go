package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Decide answers a share request (R61). Always accept makes the sender a
// contact and accepts their other requests; Block and report blocks them,
// drops them as a contact, hides everything they sent and tells the admins
// (R71). Undo lifts a block but never makes the sender a contact again.
func (s *Service) Decide(ctx context.Context, owner kernel.OwnerID, id, decision string) (SharedItem, error) {
	return s.DecideBecause(ctx, owner, id, decision, "")
}

// DecideBecause is Decide with the person's reason, which a Block and
// report passes on to the admins with the report.
func (s *Service) DecideBecause(ctx context.Context, owner kernel.OwnerID, id, decision, reason string) (SharedItem, error) {
	now := s.d.Clock.Now()
	var row *Shared
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		var err error
		if row, err = s.visible(ctx, r, owner, id); err != nil {
			return err
		}
		if err := row.Recipient.Decide(decision, now); err != nil {
			return err
		}
		if err := r.UpdateRecipient(ctx, &row.Recipient); err != nil {
			return err
		}
		if err := s.follow(ctx, r, row, decision, now); err != nil {
			return err
		}
		return rec.add(ctx, owner, sharingdomain.EventShareDecided, "", id, now)
	})
	if err != nil {
		return SharedItem{}, err
	}
	if decision == sharingdomain.ShareBlock {
		if err := s.report(ctx, row, reason); err != nil {
			return SharedItem{}, err
		}
	}
	return s.item(ctx, row, nil)
}

// follow does what an answer means for the sender's other shares.
func (s *Service) follow(ctx context.Context, r Repo, row *Shared, decision string, now time.Time) error {
	owner, sender := row.Recipient.Person, row.Copy.Owner
	switch decision {
	case sharingdomain.ShareAcceptAlways:
		if err := r.AddContact(ctx, owner, sender, now); err != nil {
			return err
		}
		return s.eachFrom(ctx, r, owner, sender, row.Copy.ID, func(o *sharingdomain.Recipient) {
			o.AcceptRequest(now)
		})
	case sharingdomain.ShareBlock:
		if err := r.AddBlock(ctx, owner, sender, now); err != nil {
			return err
		}
		if err := r.RemoveContact(ctx, owner, sender); err != nil {
			return err
		}
		return s.eachFrom(ctx, r, owner, sender, row.Copy.ID, func(o *sharingdomain.Recipient) { o.Hide(now) })
	}
	return nil
}

// eachFrom changes every other share sender sent owner.
func (s *Service) eachFrom(ctx context.Context, r Repo, owner, sender kernel.OwnerID, except string, change func(*sharingdomain.Recipient)) error {
	rows, err := r.ListShared(ctx, owner, sender)
	if err != nil {
		return err
	}
	for i := range rows {
		if rows[i].Copy.ID == except {
			continue
		}
		before := rows[i].Recipient
		change(&rows[i].Recipient)
		if rows[i].Recipient != before {
			if err := r.UpdateRecipient(ctx, &rows[i].Recipient); err != nil {
				return err
			}
		}
	}
	return nil
}

// Undo takes back the last answer to a share (R61): a block is lifted and
// what it hid comes back; always accept stops.
func (s *Service) Undo(ctx context.Context, owner kernel.OwnerID, id string) (SharedItem, error) {
	now := s.d.Clock.Now()
	var row *Shared
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		var err error
		if row, err = s.undoable(ctx, r, owner, id); err != nil {
			return err
		}
		was := row.Recipient.State
		if err := row.Recipient.Undo(now); err != nil {
			return err
		}
		if err := r.UpdateRecipient(ctx, &row.Recipient); err != nil {
			return err
		}
		if err := s.unfollow(ctx, r, row, was, now); err != nil {
			return err
		}
		return rec.add(ctx, owner, sharingdomain.EventShareDecided, "", id, now)
	})
	if err != nil {
		return SharedItem{}, err
	}
	return s.item(ctx, row, nil)
}

func (s *Service) unfollow(ctx context.Context, r Repo, row *Shared, was string, now time.Time) error {
	owner, sender := row.Recipient.Person, row.Copy.Owner
	switch was {
	case sharingdomain.ShareBlocked:
		if err := r.RemoveBlock(ctx, owner, sender); err != nil {
			return err
		}
		return s.eachFrom(ctx, r, owner, sender, row.Copy.ID, func(o *sharingdomain.Recipient) { o.Unhide(now) })
	case sharingdomain.ShareAccepted:
		return r.RemoveContact(ctx, owner, sender)
	}
	return nil
}
