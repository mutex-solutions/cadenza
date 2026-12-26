package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Answering together: an invited person with Can edit answers, comments,
// approves, puts versions back and attaches as the owner does. Each of these
// calls takes a Reach. What an invited person writes keeps their name (Author);
// "" is the owner or the owner's agent.

// shown is the person's name for people; somebody whose account is gone has none.
func (n PersonName) shown() string {
	if n.Handle == "" && (n.Label == "" || n.Label == "@") {
		return "somebody"
	}
	return n.Label
}

// Part names something inside an artifact, by which a call may name the
// artifact.
type Part struct{ Kind, ID string }

// Kinds of Part.
const (
	PartQuestion = "question"
	PartPost     = "post"
	PartReply    = "reply"
)

// PersonName is a person as others may know them.
type PersonName struct {
	Handle string
	// Label is the name they gave themselves, else their handle. Anybody may
	// call themselves anything, so an agent never reads it.
	Label string
}

// Together stores what people do on one artifact beside its owner.
type Together interface {
	// PartPlace is the artifact a part is in and whose it is, whoever asks:
	// ResolvePart decides who may know.
	PartPlace(ctx context.Context, p Part) (owner kernel.OwnerID, artifactID string, err error)
	PersonName(ctx context.Context, person kernel.OwnerID) (PersonName, error)
	// VersionAuthor is the invited person who made a version ("" for none),
	// whether their agent wrote it, and the version put back (0 for none).
	VersionAuthor(ctx context.Context, owner kernel.OwnerID, artifactID string, version int) (kernel.OwnerID, bool, int, error)
	// DeleteAttachedBy takes away what the person's replies on the artifact
	// gave agents and nobody else's reply did, and returns those grants; with
	// "" what everybody but the owner gave.
	DeleteAttachedBy(ctx context.Context, owner kernel.OwnerID, artifactID string, person kernel.OwnerID) ([]permissiondomain.Grant, error)
}

// own is an owner's reach to what is theirs, as their own calls have it.
func own(owner kernel.OwnerID, id string) Reach {
	return Reach{owner: owner, caller: owner, id: id, role: librarydomain.RoleOwner, least: librarydomain.RoleOwner}
}

// author is who writes, as it is stored.
func (x Reach) author() kernel.OwnerID {
	if x.Owned() {
		return ""
	}
	return x.caller
}

// ResolvePart is Resolve for a call that names a question, a version or a
// reply. For the caller's own it is the owner's reach. So it is for one that
// is nowhere and for one the caller may not use, and the call then finds
// nothing: those two answer alike, whatever else is wrong with the call.
func (s *Service) ResolvePart(ctx context.Context, c Caller, p Part, least string) (Reach, error) {
	if c.Account == "" || c.SessionID != "" {
		return Reach{}, kernel.NotFound("%s not found", p.Kind)
	}
	owner, id, err := s.store.PartPlace(ctx, p)
	if kernel.Is(err, kernel.KindNotFound) || err == nil && owner == c.Account {
		return own(c.Account, id), nil
	}
	if err != nil {
		return Reach{}, err
	}
	x, err := s.Resolve(ctx, c, id, least)
	if kernel.Is(err, kernel.KindNotFound) {
		return own(c.Account, ""), nil
	}
	return x, err
}

// holdFor is hold for whoever makes the change. For an invited person the
// locks of both accounts come first, and under the locks it asks again what
// they may do (holdShared).
func holdFor(ctx context.Context, r Repo, x Reach, in holding) (held, error) {
	if !x.Owned() {
		if x.Agent() || in.id != x.id {
			return held{}, kernel.NotFound("artifact not found")
		}
		if err := LockBoth(ctx, r, x.owner, x.caller); err != nil {
			return held{}, err
		}
	}
	w, err := hold(ctx, r, x.owner, in)
	if err != nil {
		return held{}, err
	}
	w.by, w.ownerRead = x, w.t.ReadAt
	if !x.Owned() {
		w.by, err = resolve(ctx, r, Caller{Account: x.caller}, x.id, x.least)
	}
	return w, err
}

// wrote ends an invited person's change: the artifact is news to its owner,
// whose read mark stays where it was, and not to who made the change. now is
// taken under the locks: one from before them could be older than the owner's
// last look, and the change would not be news.
func (w held) wrote(ctx context.Context, r Repo, now time.Time) error {
	if w.by.Owned() {
		return nil
	}
	at := now
	if at.UnixMilli() <= w.ownerRead.UnixMilli() { // marks are kept in milliseconds
		at = w.ownerRead.Add(time.Millisecond)
	}
	w.t.ReadAt, w.t.UpdatedAt = w.ownerRead, at
	if err := r.UpdateThread(ctx, w.t); err != nil {
		return err
	}
	if w.by.Agent() {
		return nil
	} // the person has not seen it yet
	return r.MarkMemberRead(ctx, w.by, at)
}

// justAnswered says who was first, when err refuses an answer to q because
// somebody else answered it: the first answer counts, and the second person
// learns whose it is. Any other error passes through.
func justAnswered(ctx context.Context, r Repo, by Reach, q *Question, err error) error {
	if !kernel.Is(err, kernel.KindConflict) {
		return err
	}
	first, ferr := r.AnswerFor(ctx, q.Owner, q.ID)
	if kernel.Is(ferr, kernel.KindNotFound) || ferr == nil && first.Author == by.author() {
		return err
	}
	if ferr != nil {
		return ferr
	}
	who := first.Author
	if who == "" {
		who = q.Owner
	}
	name, nerr := r.PersonName(ctx, who)
	if nerr != nil {
		return nerr
	}
	return kernel.Conflict("%s just answered", name.shown()).WithReason(kernel.ReasonJustAnswered).
		WithFix("read their answer; yours was not sent").WithArtifact(q.ThreadID)
}

// mayChange refuses an invited person who changes or takes back what somebody
// else wrote; the owner may change anybody's.
func mayChange(by Reach, rep *Reply) error {
	if by.Owned() || rep.Author == by.caller {
		return nil
	}
	return kernel.Forbidden("somebody else wrote this, so you can't change it").WithFix("add a comment instead")
}

// mayAttach refuses an artifact an invited person can't attach: one they
// can't open is not there for them, and one its owner keeps from agents is the
// owner's alone to give, since attaching it would open it to them.
func mayAttach(ctx context.Context, r Repo, w held, id string) error {
	if w.by.Owned() {
		return nil
	}
	x, err := resolve(ctx, r, Caller{Account: w.by.caller}, id, librarydomain.RoleView)
	if kernel.Is(err, kernel.KindNotFound) || err == nil && x.owner != w.by.owner {
		return kernel.NotFound("artifact %s not found", id).WithFix("attach something of the same owner that you can open")
	}
	if err != nil {
		return err
	}
	set, err := r.GetArtifactSetting(ctx, x.owner, id)
	if err != nil {
		return err
	}
	switch set.Rule.Kind() {
	case permissiondomain.RuleFollow, permissiondomain.RuleAllAgents:
		if !set.Hidden {
			return nil
		}
	}
	name, err := r.PersonName(ctx, x.owner)
	if err != nil {
		return err
	}
	return kernel.Forbidden("only %s can attach this", name.shown()).WithReason(kernel.ReasonOwnerOnly).
		WithFix("send it without this artifact").WithArtifact(id)
}

// endAttached takes away what everybody but the owner attached on an artifact
// that is being deleted: nobody of them is let in again.
func endAttached(ctx context.Context, r Repo, rec *recorder, t *Thread, by TraceActor, now time.Time) error {
	grants, err := r.DeleteAttachedBy(ctx, t.Owner, t.ID, "")
	if err != nil {
		return err
	}
	return rec.revoked(ctx, grants, by, now)
}
