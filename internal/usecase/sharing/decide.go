package sharing

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Decide answers a share request. Always accept makes the sender a
// contact and accepts their other requests, artifacts too; Block and report blocks them,
// drops them as a contact, hides everything they sent and tells the admins.
// Undo lifts a block but never makes the sender a contact again.
func (s *Service) Decide(ctx context.Context, owner kernel.OwnerID, id, decision string) (SharedItem, error) {
	return s.Answer(ctx, owner, id, Answer{Decision: decision})
}

// Answer is what a person says to a share request.
type Answer struct {
	Decision string
	// Reason goes to the admins with a Block and report.
	Reason string
	// As is the handle the sender will know them by, when they had none
	// others could see: accepting makes it live.
	As string
}

// Answer is Decide with all that a person can say.
func (s *Service) Answer(ctx context.Context, owner kernel.OwnerID, id string, in Answer) (SharedItem, error) {
	if had, err := personOn(ctx, s.d.Store, id, owner, s.d.Clock.Now()); err != nil {
		return SharedItem{}, err
	} else if had.Person != "" {
		return s.decideOriginal(ctx, had, in)
	}
	return s.answerCopy(ctx, owner, id, in)
}

func (s *Service) answerCopy(ctx context.Context, owner kernel.OwnerID, id string, in Answer) (SharedItem, error) {
	decision, reason := in.Decision, in.Reason
	accepts := decision == sharingdomain.ShareAcceptOnce || decision == sharingdomain.ShareAcceptAlways
	var err error
	switch {
	case decision == sharingdomain.ShareBlock:
		err = s.checkBlockReason(ctx, owner, id, reason)
	case accepts:
		_, err = s.keep(ctx, owner, "")
	}
	if err != nil {
		return SharedItem{}, err
	}
	now := s.d.Clock.Now()
	var row *Shared
	err = s.tx(ctx, func(r Repo, rec *recorder) error {
		var err error
		if err = lockWithSender(ctx, r, owner, id); err != nil {
			return err
		}
		if row, err = s.visible(ctx, r, owner, id); err != nil {
			return err
		}
		if err := row.Recipient.Decide(decision, now); err != nil {
			return err
		}
		if err := r.UpdateRecipient(ctx, &row.Recipient); err != nil {
			return err
		}
		if err := s.follow(ctx, r, rec, row, decision, now); err != nil {
			return err
		}
		if err := rec.add(ctx, owner, sharingdomain.EventShareDecided, "", id, now); err != nil || !accepts {
			return err
		}
		_, err = s.goLive(ctx, r, owner, in.As)
		return err
	})
	if err != nil {
		return SharedItem{}, err
	}
	if decision == sharingdomain.ShareBlock {
		if err := s.report(ctx, row, reason); err != nil {
			return SharedItem{}, err
		}
	}
	return s.ownItem(ctx, row)
}

// lockSender takes the lock of whoever sent copy id, as each of their sends
// does.
func lockSender(ctx context.Context, r Repo, id string) error {
	sender, err := senderOf(ctx, r, id)
	if err != nil {
		return err
	}
	return r.LockOwner(ctx, sender)
}

// lockWithSender is lockSender for an answer that can also accept artifacts
// (acceptWaiting), which takes the lock of the person too.
func lockWithSender(ctx context.Context, r Repo, person kernel.OwnerID, id string) error {
	sender, err := senderOf(ctx, r, id)
	if err != nil {
		return err
	}
	return library.LockBoth(ctx, r, person, sender)
}

func senderOf(ctx context.Context, r Repo, id string) (kernel.OwnerID, error) {
	c, err := r.GetCopy(ctx, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return "", missingShare()
	}
	if err != nil {
		return "", err
	}
	return c.Owner, nil
}

// follow applies an answer to what else it covers: the person's other copies
// of the same original, or everything from the sender.
func (s *Service) follow(ctx context.Context, r Repo, rec *recorder, row *Shared, decision string, now time.Time) error {
	owner, sender := row.Recipient.Person, row.Copy.Owner
	switch decision {
	case sharingdomain.ShareAcceptAlways:
		if err := r.AddContact(ctx, owner, sender, now); err != nil {
			return err
		}
		if err := s.acceptWaiting(ctx, r, rec, owner, sender, now); err != nil {
			return err
		}
		return s.eachFrom(ctx, r, owner, sender, "", func(o *sharingdomain.Recipient) { o.AcceptRequest(now) })
	case sharingdomain.ShareBlock:
		if err := r.AddBlock(ctx, owner, sender, now); err != nil {
			return err
		}
		if err := r.RemoveContact(ctx, owner, sender); err != nil {
			return err
		}
		return s.eachFrom(ctx, r, owner, sender, row.Copy.ID, func(o *sharingdomain.Recipient) { o.Hide(now) })
	}
	return answerOthers(ctx, r, row, decision, now)
}

// eachFrom changes every share sender sent owner, but not the copy except.
func (s *Service) eachFrom(ctx context.Context, r Repo, owner, sender kernel.OwnerID, except string, change func(*sharingdomain.Recipient)) error {
	rows, err := r.ListReceived(ctx, owner, sender)
	if err != nil {
		return err
	}
	for i := range rows {
		if rows[i].Recipient.CopyID == except {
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

// RemoveShared takes a copy the person accepted out of their library, with
// their other copies of the same original, or one of those would show in its
// place. The sender isn't told and stays a contact; to send it again they first
// remove their copy.
func (s *Service) RemoveShared(ctx context.Context, owner kernel.OwnerID, id string) error {
	now := s.d.Clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		if err := lockSender(ctx, r, id); err != nil {
			return err
		}
		row, err := s.shared(ctx, r, owner, id)
		if err != nil {
			return err
		}
		if !row.Recipient.Visible() && row.Recipient.State != sharingdomain.ShareRemoved {
			return missingShare()
		}
		before := row.Recipient
		if err := row.Recipient.Remove(now); err != nil || row.Recipient == before {
			return err
		}
		if err := r.UpdateRecipient(ctx, &row.Recipient); err != nil {
			return err
		}
		if err := removeOthers(ctx, r, row, now); err != nil {
			return err
		}
		return rec.add(ctx, owner, sharingdomain.EventShareDecided, "", id, now)
	})
}

// Undo takes back the last answer to a share: a block is lifted and
// what it hid comes back; always accept stops; a removed copy is back.
func (s *Service) Undo(ctx context.Context, owner kernel.OwnerID, id string) (SharedItem, error) {
	if had, err := personOn(ctx, s.d.Store, id, owner, s.d.Clock.Now()); err != nil {
		return SharedItem{}, err
	} else if had.Person != "" {
		return s.undoDecline(ctx, had)
	}
	now := s.d.Clock.Now()
	var row *Shared
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		var err error
		if err = lockSender(ctx, r, id); err != nil {
			return err
		}
		if row, err = s.undoable(ctx, r, owner, id); err != nil {
			return err
		}
		was := row.Recipient
		if was.State == sharingdomain.ShareAccepted && was.Prev == "" {
			return nil // back already: the first answer to Undo was lost
		}
		if err := notBlocked(ctx, r, row, was.State); err != nil {
			return err
		}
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
	return s.ownItem(ctx, row)
}

// notBlocked refuses to bring back a copy whose sender the person blocked
// since: a block hides everything from them until it is lifted.
func notBlocked(ctx context.Context, r Repo, row *Shared, was string) error {
	if was == sharingdomain.ShareBlocked {
		return nil
	}
	blocked, err := r.IsBlocked(ctx, row.Recipient.Person, row.Copy.Owner)
	if err != nil || !blocked {
		return err
	}
	return kernel.Conflict("you blocked who sent this").WithFix("unblock them in Settings → People first")
}

func (s *Service) unfollow(ctx context.Context, r Repo, row *Shared, was sharingdomain.Recipient, now time.Time) error {
	owner, sender := row.Recipient.Person, row.Copy.Owner
	switch was.State {
	case sharingdomain.ShareBlocked:
		if err := r.RemoveBlock(ctx, owner, sender); err != nil {
			return err
		}
		return s.eachFrom(ctx, r, owner, sender, row.Copy.ID, func(o *sharingdomain.Recipient) { o.Unhide(now) })
	case sharingdomain.ShareAccepted:
		if err := r.RemoveContact(ctx, owner, sender); err != nil {
			return err
		}
	}
	return undoOthers(ctx, r, row, was, now)
}
