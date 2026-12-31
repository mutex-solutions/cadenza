package library

import (
	"cmp"
	"context"
	"slices"
	"time"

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
//  3. the machine (SubjectLive), which removing the machine takes first; by
//     id when there are several (lockMachines)
//  4. the artifacts (GetThreadForUpdate), by id when there are several
//  5. their questions, replies, grants and requests

// holding is what a change by the owner needs locked: an artifact, the
// machines of the agent sessions a reply on it may go to, and the artifacts
// the reply attaches.
type holding struct {
	id                 string
	sessions, attached []string
	maker              *Thread // only the immutable machine and session, if already read
}

// held is an artifact locked for a change by its owner.
type held struct {
	t *Thread
	// machines are the machines of the sessions a reply may go to, by
	// session, and live which of the locked machines are still there.
	machines map[string]string
	live     map[string]bool
	// by is who makes the change, and ownerRead when the owner had looked.
	by            Reach
	ownerRead     time.Time
	authorAgent   string
	replyVersions map[string]int // post id to version for a batch of answers
}

// makerLive is whether the machine of the agent that made the artifact is
// still there.
func (w held) makerLive() bool { return w.live[w.t.MachineID] }

// machineOf is the locked machine of a session, false when it wasn't locked.
func (w held) machineOf(sessionID string) (string, bool) {
	if sessionID == w.t.SessionID {
		return w.t.MachineID, true
	}
	m, ok := w.machines[sessionID]
	return m, ok
}

// hold locks the machines, then the artifact and those a reply on it
// attaches.
func hold(ctx context.Context, r Repo, owner kernel.OwnerID, in holding) (held, error) {
	id := in.id
	// Artifacts and sessions never change machines, so this needs no lock.
	var err error
	t := in.maker
	if t == nil {
		t, err = r.GetThread(ctx, owner, id)
		if err != nil {
			return held{}, err
		}
	}
	w := held{machines: map[string]string{}}
	machines := []string{t.MachineID}
	for _, sid := range in.sessions {
		if sid == t.SessionID {
			continue // on the artifact's machine: machineOf knows it
		}
		m, err := sessionMachine(ctx, r, owner, sid)
		if err != nil {
			return held{}, err
		}
		if m != "" {
			w.machines[sid] = m
			machines = append(machines, m)
		}
	}
	if w.live, err = lockMachines(ctx, r, owner, machines); err != nil {
		return held{}, err
	}
	ids := append([]string{id}, in.attached...)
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

// sendSessions are the sessions the items of a send may go to, read before
// the locks: for each the one the owner names, else the one that asked or
// made the version. An item that names nothing known is refused later, by
// its name.
func sendSessions(ctx context.Context, r Repo, owner kernel.OwnerID, in SendAnswersInput) ([]string, error) {
	seen := map[string]bool{}
	var ids []string
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, c := range in.Comments {
		p, err := r.GetPost(ctx, owner, c.PostID)
		if err != nil && !kernel.Is(err, kernel.KindNotFound) {
			return nil, err
		}
		if err == nil {
			add(cmp.Or(c.SessionID, p.SessionID))
		}
	}
	questions := make([]string, 0, len(in.Answers)+1)
	for _, a := range in.Answers {
		questions = append(questions, a.QuestionID)
	}
	if v := in.Review; v != nil {
		questions = append(questions, v.QuestionID)
	}
	sessions, err := r.QuestionSessions(ctx, owner, questions)
	if err != nil {
		return nil, err
	}
	// Keep input order, including an explicit target only for a known question.
	target := func(id, to string) {
		if session, ok := sessions[id]; ok {
			add(cmp.Or(to, session))
		}
	}
	for _, a := range in.Answers {
		target(a.QuestionID, a.SessionID)
	}
	if v := in.Review; v != nil {
		target(v.QuestionID, v.SessionID)
	}
	return ids, nil
}

// sessionMachine is the machine an agent session is on, "" when it is gone.
func sessionMachine(ctx context.Context, r Repo, owner kernel.OwnerID, sessionID string) (string, error) {
	if sessionID == "" {
		return "", nil
	}
	as, err := r.GetAgentSession(ctx, owner, sessionID)
	if kernel.Is(err, kernel.KindNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return as.MachineID, nil
}

// lockMachines locks machines by id, "" for none, and says which are live.
func lockMachines(ctx context.Context, r Repo, owner kernel.OwnerID, ids []string) (map[string]bool, error) {
	ids = slices.Clone(ids)
	slices.Sort(ids)
	live := map[string]bool{}
	for _, id := range slices.Compact(ids) {
		if id == "" {
			continue
		}
		ok, err := r.SubjectLive(ctx, owner, permissiondomain.ScopeMachine, id)
		if err != nil {
			return nil, err
		}
		live[id] = ok
	}
	return live, nil
}

// holdSession locks the machine of an agent that is about to post, ask or
// acknowledge something, and refuses if its session ended since the call came
// in: nothing of it is stored any more, and nobody would pick up an answer.
// account says that it needs the account's lock too, as what may start an
// artifact does.
func holdSession(ctx context.Context, r Repo, a Actor, account bool) error {
	if account {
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
