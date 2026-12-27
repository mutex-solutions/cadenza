package library

import (
	"context"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// What the owner sent waits for its agent session only while that session
// can still edit the artifact: one the owner removed, or lowered to reading,
// gets nothing it has not picked up yet. The reply stays with the owner as
// not picked up, who can send it to another agent.

// reader answers, for one session and one read, whether replies of an
// artifact still reach it; each artifact is looked up once.
type reader struct {
	r      Repo
	a      Actor
	now    time.Time
	thread map[string]bool
	gone   map[string]bool // deleted artifacts of others: Undo may give their replies back
}

func newReader(r Repo, a Actor, now time.Time) *reader {
	return &reader{r: r, a: a, now: now, thread: map[string]bool{}, gone: map[string]bool{}}
}

// gets reports whether the session still gets replies in the artifact.
func (x *reader) gets(ctx context.Context, threadID string) (bool, error) {
	if err := x.ownOf(ctx, []string{threadID}); err != nil {
		return false, err
	}
	if ok, seen := x.thread[threadID]; seen {
		return ok, nil
	}
	return x.asked(ctx, threadID)
}

// asked is gets for an artifact that MadeBy didn't say the session made. In a
// deleted one only its maker still gets what was sent: the permission to edit
// went with the artifact, so nothing shows that another session has it.
func (x *reader) asked(ctx context.Context, threadID string) (bool, error) {
	ok, err := x.edits(ctx, threadID)
	if kernel.Is(err, kernel.KindNotFound) {
		if ok, err = x.r.MadeDeleted(ctx, x.a.Owner, x.a.SessionID, threadID); ok && err == nil {
			ok, err = x.r.SessionLiveSince(ctx, x.a.Owner, x.a.SessionID, liveSince(x.now))
		} else {
			x.gone[threadID] = true
		}
	}
	if err != nil {
		return false, err
	}
	x.thread[threadID] = ok
	return ok, nil
}

// edits reports whether the session may edit the artifact, "not found" when
// it is deleted.
func (x *reader) edits(ctx context.Context, threadID string) (bool, error) {
	t, err := x.r.GetThread(ctx, x.a.Owner, threadID)
	if err != nil {
		return false, err
	}
	ok, by, err := writesBy(ctx, x.r, t, x.now, x.a.SessionID)
	if by != permissiondomain.EditSetting {
		return ok, err
	}
	// A delete between the two reads takes grants away, also one that only lets
	// the session view, and leaves the setting. So the artifact must still be
	// there.
	_, err = x.r.GetThread(ctx, x.a.Owner, threadID)
	return err == nil, err
}

// kept are the replies of reps the session still gets, and whether some
// were left out.
func (x *reader) kept(ctx context.Context, reps []Reply) ([]Reply, bool, error) {
	if err := x.own(ctx, reps); err != nil {
		return nil, false, err
	}
	out := make([]Reply, 0, len(reps))
	for i := range reps {
		ok, err := x.gets(ctx, reps[i].ThreadID)
		if err != nil {
			return nil, false, err
		}
		if ok {
			out = append(out, reps[i])
		}
	}
	return out, len(out) != len(reps), nil
}

// own decides the artifacts of reps the session made itself with one read
// for all of them: it gets their replies while it lives (see writes). The
// others, few, are asked one by one.
func (x *reader) own(ctx context.Context, reps []Reply) error {
	var ids []string
	asked := map[string]bool{}
	for i := range reps {
		if id := reps[i].ThreadID; !asked[id] {
			asked[id] = true
			ids = append(ids, id)
		}
	}
	return x.ownOf(ctx, ids)
}

func (x *reader) ownOf(ctx context.Context, ids []string) error {
	ids = slices.DeleteFunc(ids, func(id string) bool { _, seen := x.thread[id]; return seen })
	if len(ids) == 0 {
		return nil
	}
	made, live, err := x.r.MadeBy(ctx, x.a.Owner, x.a.SessionID, ids, liveSince(x.now))
	for id := range made {
		x.thread[id] = live
	}
	return err
}

// stillGets refuses a session that no longer gets the artifact's replies
// (lostEditing).
func (s *Service) stillGets(ctx context.Context, x *reader, threadID string, missing error) error {
	ok, err := x.gets(ctx, threadID)
	if err != nil || ok {
		return err
	}
	return s.lostEditing(ctx, x.a, threadID, missing)
}

// lostEditing refuses a session reading the answers of what it asked in an
// artifact it can't edit any more. One the session can't see is missing to
// it, as an id nobody has.
func (s *Service) lostEditing(ctx context.Context, a Actor, threadID string, missing error) error {
	t, err := getThread(ctx, s.store, a, threadID)
	if err != nil {
		return err
	}
	p, err := s.policy(ctx, a, threadID)
	if err != nil {
		return err
	}
	if decide(p, t) == permissiondomain.Unseen {
		return missing
	}
	return kernel.Forbidden("your human took away your permission to edit artifact %s, so its answers are not for this session any more", threadID).
		WithFix("go on without them, or ask again: `cadenza open %s --edit`", threadID)
}
