package library

import (
	"context"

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
	thread map[string]bool
}

func newReader(r Repo, a Actor) *reader { return &reader{r: r, a: a, thread: map[string]bool{}} }

// gets reports whether the session still gets replies in the artifact. A
// deleted artifact changes nothing: its replies are as they were.
func (x *reader) gets(ctx context.Context, threadID string) (bool, error) {
	if ok, seen := x.thread[threadID]; seen {
		return ok, nil
	}
	t, err := x.r.GetThread(ctx, x.a.Owner, threadID)
	ok := true
	switch {
	case kernel.Is(err, kernel.KindNotFound):
	case err != nil:
		return false, err
	default:
		if ok, err = writes(ctx, x.r, t, x.a.SessionID); err != nil {
			return false, err
		}
		// A session on the computer of the agent that made it can take the
		// artifact over, and the one it was taken over from keeps what was
		// sent to it: for those, nothing was taken away.
		ok = ok || !t.OwnerMade() && t.MachineID == x.a.MachineID
	}
	x.thread[threadID] = ok
	return ok, nil
}

// kept are the replies of reps the session still gets, and whether some
// were left out.
func (x *reader) kept(ctx context.Context, reps []Reply) ([]Reply, bool, error) {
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

// lostEditing refuses a session reading the answers of what it asked in an
// artifact it can't edit any more.
func lostEditing(threadID string) error {
	return kernel.Forbidden("your human took away your permission to edit artifact %s, so its answers are not for this session any more", threadID).
		WithFix("go on without them, or ask again with `cadenza open %s --edit`", threadID)
}
