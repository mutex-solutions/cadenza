package library

import (
	"context"
	"slices"
	"time"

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
}

func newReader(r Repo, a Actor, now time.Time) *reader {
	return &reader{r: r, a: a, now: now, thread: map[string]bool{}}
}

// gets reports whether the session still gets replies in the artifact. A
// deleted artifact changes nothing: its replies are as they were.
func (x *reader) gets(ctx context.Context, threadID string) (bool, error) {
	if err := x.ownOf(ctx, []string{threadID}); err != nil {
		return false, err
	}
	if ok, seen := x.thread[threadID]; seen {
		return ok, nil
	}
	return x.asked(ctx, threadID)
}

// asked is gets for an artifact the session is known not to have made.
func (x *reader) asked(ctx context.Context, threadID string) (bool, error) {
	t, err := x.r.GetThread(ctx, x.a.Owner, threadID)
	ok := true
	switch {
	case kernel.Is(err, kernel.KindNotFound):
	case err != nil:
		return false, err
	default:
		if ok, err = writes(ctx, x.r, t, x.now, x.a.SessionID); err != nil {
			return false, err
		}
	}
	x.thread[threadID] = ok
	return ok, nil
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

// lostEditing refuses a session reading the answers of what it asked in an
// artifact it can't edit any more.
func lostEditing(threadID string) error {
	return kernel.Forbidden("your human took away your permission to edit artifact %s, so its answers are not for this session any more", threadID).
		WithFix("go on without them, or ask again: `cadenza open %s --edit`", threadID)
}
