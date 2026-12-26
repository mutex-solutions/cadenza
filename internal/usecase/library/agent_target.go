package library

// Which artifact a post or a question goes to, and saving it.

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// target is the thread a post or question goes to: the one the agent named
// (checked against policy), a forced new one, or the session's latest.
type target struct {
	id       string
	forceNew bool
	// anyLatest continues the session's latest open thread whatever its
	// title: a question about it asked without context from inside the
	// server (agents always name the artifact or post a decision).
	anyLatest bool
	title     string // for a new thread
	gate      *gate
}

// resolveThread picks the thread for a post or question:
// an explicit thread id the agent may continue, a forced new thread, or the
// session's latest open thread, else a new one.
func (s *Service) resolveThread(ctx context.Context, r Repo, a Actor, tg target) (*Thread, bool, hand, error) {
	switch {
	case tg.id != "" && tg.forceNew:
		return nil, false, 0, kernel.Invalid("thread_id and new_thread cannot be used together")
	case tg.id != "":
		t, err := getThreadForUpdate(ctx, r, a, tg.id)
		if err != nil {
			return nil, false, 0, err
		}
		h, err := mayWrite(tg.gate, a, t, tg.id)
		if err != nil {
			return nil, false, 0, err
		}
		if err := stillEditable(ctx, r, a, h, t); err != nil {
			return nil, false, 0, err
		}
		if !t.Open() {
			return nil, false, 0, kernel.Conflict("artifact %s is archived", tg.id).WithFix("post without --artifact, which starts a new artifact")
		}
		return t, false, h, nil
	case tg.forceNew:
	default:
		// New work is a new artifact: nothing is guessed from titles. Agents
		// name the artifact with --artifact to add a version; only the
		// server's own context-free questions continue.
		if tg.anyLatest {
			t, err := latestOpenForUpdate(ctx, r, a)
			if err == nil {
				return t, false, handOwn, nil
			}
			if !kernel.Is(err, kernel.KindNotFound) {
				return nil, false, 0, err
			}
		}
	}
	if tg.title == "" {
		return nil, false, 0, kernel.Invalid("a new artifact needs a title").WithFix("give the post a title")
	}
	return NewThread(a, tg.title, s.clock.Now()), true, handOwn, nil
}

// saveThread stores a thread a post or question just went to: a new one
// with its thread.created event, else its changes.
func (s *Service) saveThread(ctx context.Context, r Repo, rec *recorder, a Actor, t *Thread, created bool) error {
	if !created {
		return r.UpdateThread(ctx, t)
	}
	if err := r.LockOwner(ctx, a.Owner); err != nil {
		return err
	}
	if err := s.checkQuota(ctx, r, a.Owner); err != nil {
		return err
	}
	if err := r.CreateThread(ctx, t); err != nil {
		return err
	}
	_, err := rec.add(ctx, s.event(a, eventlogdomain.EventThreadCreated, t.ID, t.ID, t.UpdatedAt))
	return err
}

// checkQuota refuses a new artifact over the account's limit. The count is
// read in the transaction that adds the artifact.
func (s *Service) checkQuota(ctx context.Context, r Repo, owner kernel.OwnerID) error {
	return s.checkQuotaWith(ctx, r, owner, nil)
}

// checkNoteQuota is checkQuota for a note being begun. The notes that are no
// artifact yet count too, as each of them will be one.
func (s *Service) checkNoteQuota(ctx context.Context, r Repo, owner kernel.OwnerID) error {
	return s.checkQuotaWith(ctx, r, owner, r.CountDrafts)
}

func (s *Service) checkQuotaWith(ctx context.Context, r Repo, owner kernel.OwnerID, begun func(context.Context, kernel.OwnerID) (int, error)) error {
	limit := int64(0)
	if s.quota != nil {
		limit = s.quota.ArtifactLimit(owner)
	}
	if limit <= 0 {
		return nil
	}
	n, err := r.CountThreads(ctx, owner)
	if err != nil {
		return err
	}
	if begun != nil {
		notes, err := begun(ctx, owner)
		if err != nil {
			return err
		}
		n += int64(notes)
	}
	if n < limit {
		return nil
	}
	return kernel.Forbidden("this account has reached its limit of %d artifacts", limit).
		WithFix("delete old ones, or ask the server's admins for more")
}

// latestOpenForUpdate locks the session's latest open thread before reading
// its sequence, retrying when it changes hands between the two reads.
func latestOpenForUpdate(ctx context.Context, r Repo, a Actor) (*Thread, error) {
	for range 3 {
		t, err := r.LatestOpenThread(ctx, a.Owner, a.SessionID)
		if err != nil {
			return nil, err
		}
		locked, err := r.GetThreadForUpdate(ctx, a.Owner, t.ID)
		if kernel.Is(err, kernel.KindNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if locked.Open() && locked.SessionID == a.SessionID {
			return locked, nil
		}
	}
	return nil, kernel.NotFound("the session has no open artifact")
}
