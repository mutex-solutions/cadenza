package library

// Undoing a delete. Until the sweep starts to purge a deleted artifact, the
// owner can bring it back as it was. Access is the exception: what the owner
// or a removed machine ended meanwhile stays ended.

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Removed is a deleted artifact as it was.
type Removed struct {
	At time.Time
	// Thread is nil for an artifact deleted before servers kept what
	// restoring needs.
	Thread     *Thread
	BlockNames string
	// Level is the owner's access level at the delete.
	Level     permissiondomain.Level
	Setting   permissiondomain.Setting
	Grants    []RemovedGrant
	StarredAt time.Time // when the owner starred it; zero if they hadn't
	Draft     *Draft    // nil for none
}

// RemovedGrant is a grant that went with its artifact.
type RemovedGrant struct {
	Grant   permissiondomain.Grant
	Replies []string // the replies that gave it, for a grant from a reply
}

// Restoring stores what undoing a delete needs.
type Restoring interface {
	// ClaimPurge takes the deleted artifact's lock until the transaction ends
	// and reports whether it is still deleted since before or earlier. A
	// purge that holds it can't meet a restore, and the other way round.
	ClaimPurge(ctx context.Context, owner kernel.OwnerID, id string, before time.Time) (bool, error)
	// RemovedForUpdate takes the same lock and reads the deleted artifact.
	RemovedForUpdate(ctx context.Context, owner kernel.OwnerID, id string) (*Removed, error)
	// RestoreThread stores t again, with its counts made from the posts and
	// questions it has now, and forgets that it was deleted.
	RestoreThread(ctx context.Context, t *Thread, blockNames string) error
	// HoldReplies returns which of these replies are still there and keeps
	// them from being taken back until the transaction ends.
	HoldReplies(ctx context.Context, owner kernel.OwnerID, ids []string) ([]string, error)
	GetLevel(ctx context.Context, owner kernel.OwnerID) (permissiondomain.Level, error)
}

// Restore brings a deleted artifact back until its purge starts. Doing it
// again changes nothing.
func (s *Service) Restore(ctx context.Context, owner kernel.OwnerID, id string) error {
	now := s.clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		// First: the limits below count under it, and a change of the access
		// level takes it too.
		if err := r.LockOwner(ctx, owner); err != nil {
			return err
		}
		d, err := r.RemovedForUpdate(ctx, owner, id)
		if kernel.Is(err, kernel.KindNotFound) {
			if _, err := r.GetThread(ctx, owner, id); err == nil {
				return nil // restored already
			}
			return goneForGood(id)
		}
		if err != nil {
			return err
		}
		if d.Thread == nil || !now.Before(d.At.Add(DeleteGrace)) {
			return goneForGood(id)
		}
		// As when it was made: the limit is on agents' artifacts.
		if !d.Thread.OwnerMade() {
			if err := s.checkQuota(ctx, r, owner); err != nil {
				return err
			}
		}
		return bringBack(ctx, r, rec, d, now)
	})
}

func goneForGood(id string) error {
	return kernel.NotFound("artifact %s can't be brought back", id).
		WithFix("a deleted artifact can be brought back for %d days; after that it is removed for good", DeleteGraceDays)
}

// bringBack stores the artifact and what went with it. Access comes first:
// its locks on machines are taken before those on questions, as removing a
// machine does.
func bringBack(ctx context.Context, r Repo, rec *recorder, d *Removed, now time.Time) error {
	t := d.Thread
	record := func(kind, ref string) error {
		_, err := rec.add(ctx, ownerEvent(t.Owner, kind, t, ref, now))
		return err
	}
	// RestoreThread locks the questions, which removing the machine closes.
	machines, err := restoredMachines(ctx, r, d)
	if err != nil {
		return err
	}
	if _, err := lockMachines(ctx, r, t.Owner, machines); err != nil {
		return err
	}
	if err := restoreAccess(ctx, r, d, record); err != nil {
		return err
	}
	if t.Archived() {
		// Retention counts from the last change, and would delete it again.
		read := !t.Unread()
		t.UpdatedAt = now
		if read {
			t.MarkRead(now)
		}
	}
	if err := r.RestoreThread(ctx, t, d.BlockNames); err != nil {
		return err
	}
	if !d.StarredAt.IsZero() {
		if _, err := r.AddStar(ctx, t.Owner, t.ID, d.StarredAt); err != nil {
			return err
		}
		if err := record(eventlogdomain.EventStarChanged, t.ID); err != nil {
			return err
		}
	}
	if err := restoreDraft(ctx, r, d.Draft, record); err != nil {
		return err
	}
	return record(eventlogdomain.EventArtifactRestored, t.ID)
}

// restoredMachines are the machines of the artifact's agent and of whom its
// rule and grants let in.
func restoredMachines(ctx context.Context, r Repo, d *Removed) ([]string, error) {
	ids := []string{d.Thread.MachineID, d.Setting.Rule.MachineID()}
	for i := range d.Grants {
		g := &d.Grants[i].Grant
		id := g.SubjectID
		if g.Scope == permissiondomain.ScopeSession {
			var err error
			if id, err = sessionMachine(ctx, r, g.Owner, id); err != nil {
				return nil, err
			}
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func restoreDraft(ctx context.Context, r Repo, d *Draft, record func(kind, ref string) error) error {
	if d == nil {
		return nil
	}
	n, err := r.CountDrafts(ctx, d.Owner)
	if err != nil {
		return err
	}
	if n >= MaxDrafts {
		return kernel.Conflict("this canvas has a draft, and you have %d drafts, the most Cadenza keeps", n).
			WithFix("publish or discard a draft, then undo again")
	}
	// Its files are still stored: no purge takes a file a deleted artifact's
	// snapshot names, and the draft takes over from it in this transaction.
	if err := r.CreateDraft(ctx, d); err != nil {
		return err
	}
	return record(eventlogdomain.EventDraftChanged, d.ID)
}

// restoreAccess gives the artifact its rule and grants back, never wider than
// the owner has left things: a lower level since the delete drops what went
// beyond it, and a machine, session or reply that ended drops what it gave.
func restoreAccess(ctx context.Context, r Repo, d *Removed, record func(kind, ref string) error) error {
	owner := d.Thread.Owner
	level, err := r.GetLevel(ctx, owner)
	if err != nil {
		return err
	}
	lowered := level < d.Level
	set := d.Setting
	if set.Rule, err = ruleLeft(ctx, r, owner, set.Rule, lowered); err != nil {
		return err
	}
	if !set.IsDefault() {
		if err := r.SaveArtifactSetting(ctx, owner, set); err != nil {
			return err
		}
		if err := record(eventlogdomain.EventAccessChanged, d.Thread.ID); err != nil {
			return err
		}
	}
	if lowered {
		return nil
	}
	for _, g := range d.Grants {
		back, err := restoreGrant(ctx, r, g)
		if err != nil {
			return err
		}
		if !back {
			continue
		}
		if err := record(eventlogdomain.EventAccessGranted, g.Grant.ID); err != nil {
			return err
		}
	}
	return nil
}

// ruleLeft is rule as the artifact gets it back: only the owner reads one
// whose own rule was for a level since lowered or a machine since removed.
func ruleLeft(ctx context.Context, r Repo, owner kernel.OwnerID, rule permissiondomain.Rule, lowered bool) (permissiondomain.Rule, error) {
	keep := !lowered || rule.Follows()
	if m := rule.MachineID(); m != "" && keep {
		var err error
		if keep, err = r.SubjectLive(ctx, owner, permissiondomain.ScopeMachine, m); err != nil {
			return rule, err
		}
	}
	if keep {
		return rule, nil
	}
	return permissiondomain.NewRule(permissiondomain.RuleOwnerOnly, "")
}

// restoreGrant stores g again if whom it lets in is still there, and for a
// grant from replies only while one of them is.
func restoreGrant(ctx context.Context, r Repo, g RemovedGrant) (bool, error) {
	live, err := r.SubjectLive(ctx, g.Grant.Owner, g.Grant.Scope, g.Grant.SubjectID)
	if err != nil || !live {
		return false, err
	}
	if g.Grant.Origin != permissiondomain.OriginReply {
		return r.GrantForReply(ctx, &g.Grant)
	}
	replies, err := r.HoldReplies(ctx, g.Grant.Owner, g.Replies)
	if err != nil {
		return false, err
	}
	for _, id := range replies {
		// The first stores the grant, the others only link to it.
		grant := g.Grant
		grant.ReplyID = id
		if _, err := r.GrantForReply(ctx, &grant); err != nil {
			return false, err
		}
	}
	return len(replies) > 0, nil
}
