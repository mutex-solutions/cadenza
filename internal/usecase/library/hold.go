package library

import (
	"context"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// The locks of a change that involves an agent's machine. Every such change,
// here and in the access, permission and sharing contexts, takes the ones it
// needs in one order, or two of them could wait for each other for ever:
//
//  1. the account (LockOwner)
//  2. the mark of a deleted artifact (RemovedForUpdate)
//  3. the machine (SubjectLive), which removing the machine takes first
//  4. the artifacts (GetThreadForUpdate), by id when there are several
//  5. their questions, replies, grants and requests

// held is an artifact locked for a change by its owner.
type held struct {
	t *Thread
	// live is whether the machine of the agent that made it is still there.
	live bool
}

// hold locks an artifact's machine, then the artifact and those a reply on
// it attaches.
func hold(ctx context.Context, r Repo, owner kernel.OwnerID, id string, attached []string) (held, error) {
	// An artifact never changes machines, so this needs no lock.
	t, err := r.GetThread(ctx, owner, id)
	if err != nil {
		return held{}, err
	}
	var w held
	if t.MachineID != "" {
		if w.live, err = r.SubjectLive(ctx, owner, permissiondomain.ScopeMachine, t.MachineID); err != nil {
			return held{}, err
		}
	}
	ids := append([]string{id}, attached...)
	slices.Sort(ids)
	for _, other := range ids {
		locked, err := r.GetThreadForUpdate(ctx, owner, other)
		if other != id && kernel.Is(err, kernel.KindNotFound) {
			continue // attachable says why it can't be attached
		}
		if err != nil {
			return held{}, err
		}
		if other == id {
			w.t = locked
		}
	}
	return w, nil
}

// holdAsker locks the machine of an agent that is about to ask the owner
// something, and refuses if its session ended since the call came in: the
// owner would get a question nobody picks up the answer to. newThread says
// the question may start an artifact, which takes the account's lock.
func holdAsker(ctx context.Context, r Repo, a Actor, newThread bool) error {
	if newThread {
		if err := r.LockOwner(ctx, a.Owner); err != nil {
			return err
		}
	}
	live, err := r.SubjectLive(ctx, a.Owner, permissiondomain.ScopeSession, a.SessionID)
	if err != nil {
		return err
	}
	if !live {
		return permission.SessionEnded()
	}
	return nil
}
