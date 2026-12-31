package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// Who may open an artifact that is somebody else's. Resolve is the only way
// to a Reach, and every call open to invited people takes one, so none of them
// can forget to ask.

// Caller is who makes a call: an account, or an agent session of it.
type Caller struct {
	Account   kernel.OwnerID
	SessionID string
	// The session's computer and agent, for what it does to its own person's notes.
	MachineID, MachineName, Agent string
}

// Reach is an artifact a caller may open, whose it is and with what role.
type Reach struct {
	// The owner lookup also gives read-only handlers the thread. Writes must reload it in their transaction.
	readThread *Thread
	session    string
	owner      kernel.OwnerID
	caller     kernel.OwnerID
	id         string
	role       string
	// least is the role the call needs: asked again before a change is stored.
	least string
	// agent is the session on a note of its own account (ownNote), else empty.
	agent Actor
}

// Agent reports whether a session makes the call: an invited person's, or with
// Owned one of the owner's own.
func (x Reach) Agent() bool { return x.session != "" }

// Owner is the account the artifact belongs to.
func (x Reach) Owner() kernel.OwnerID { return x.owner }

// Caller is the account that opens it.
func (x Reach) Caller() kernel.OwnerID { return x.caller }

// ArtifactID is the artifact.
func (x Reach) ArtifactID() string { return x.id }

// Role is librarydomain.RoleOwner, RoleEdit or RoleView.
func (x Reach) Role() string { return x.role }

// Owned reports whether the artifact is the caller's own.
func (x Reach) Owned() bool { return x.role == librarydomain.RoleOwner }

// Members stores who may open an artifact beside its owner, and their own
// marks on it.
type Members interface {
	MemberRequests
	// AgentOriginals returns accepted originals eligible for the person's agents.
	AgentOriginals(ctx context.Context, person kernel.OwnerID, id string, limit int) ([]AgentOriginal, error)
	// AgentOriginalOrOwn is AgentOriginals for one artifact, or that artifact
	// with RoleOwner when the session made it itself.
	AgentOriginalOrOwn(ctx context.Context, person kernel.OwnerID, sessionID, id string) ([]AgentOriginal, error)
	SetMemberAgents(ctx context.Context, x Reach, on bool) error
	// SharedReach is whose artifact id is and the role person has on it, or a
	// NotFound error: they are not in, one of the two accounts is suspended or
	// blocked the other, or the artifact was deleted or taken down.
	SharedReach(ctx context.Context, person kernel.OwnerID, id string) (owner kernel.OwnerID, role string, err error)
	// EndSharing removes everybody from the artifact and deletes its links,
	// for good: undoing its delete lets nobody back in.
	EndSharing(ctx context.Context, owner kernel.OwnerID, id string, at time.Time) error
	// MemberMarks are the zero Marks when the person has none.
	MemberMarks(ctx context.Context, x Reach) (Marks, error)
	MarkMemberRead(ctx context.Context, x Reach, at time.Time) error
	// StarForMember stars the artifact for the person, or with a zero time
	// takes their star away.
	StarForMember(ctx context.Context, x Reach, at time.Time) error
	// ShownFiles are the files the artifact's versions and replies show.
	ShownFiles(ctx context.Context, owner kernel.OwnerID, id string) ([]string, error)
}

// Marks are a person's own marks on somebody else's artifact.
type Marks struct {
	ReadAt, StarredAt time.Time
}

// Resolve is what the caller may do with an artifact, if it is least
// (librarydomain.Role*) or more. Missing, not allowed and not enough are one
// answer, so nobody learns that an artifact exists. Only a session that may
// open it and not change it is told so.
//
// A session can resolve a shared original, and to change it a note of its own
// person that it may edit (ownNote). Any other call of the owner's own agents
// goes through the ordinary permission checks.
func (s *Service) Resolve(ctx context.Context, c Caller, id, least string) (Reach, error) {
	ctx, end := tracework.Start(ctx, "permission.resolve")
	defer end()
	if c.SessionID != "" {
		o, d, err := s.agentOriginalTo(ctx, c, id, least)
		if err != nil {
			return Reach{}, err
		}
		if d == permissiondomain.Unseen && least == librarydomain.RoleEdit {
			return s.ownNote(ctx, c, id)
		}
		if d != permissiondomain.Read {
			return Reach{}, permission.NotFound(id)
		}
		if !librarydomain.RoleMay(o.Role, least) {
			return Reach{}, viewOnly(o.Role, least, id)
		}
		return Reach{owner: o.Owner, caller: c.Account, session: c.SessionID, id: id, role: o.Role, least: least}, nil
	}
	return resolve(ctx, s.store, c, id, least)
}

// ownWork refuses a comment or a save, which are for notes and other people's
// work, on what the session made itself. No other session is told: to it the
// artifact reads like one that is missing. An archived one takes no version
// either.
func ownWork(t *Thread) error {
	id := t.ID
	if !t.Open() {
		return archivedThread(id)
	}
	return kernel.Forbidden("artifact %s is your own; comment and note-save are for your human's notes and work other people shared", id).
		WithFix("add a version with `cadenza post --artifact %s`; answer a comment on it with `cadenza reply <id> <text>`", id)
}

// viewOnly refuses a session that may open the artifact, for its person's role.
// It can read it already, so the reason tells it nothing new. Only for one that
// may open it: any other must get permission.NotFound.
func viewOnly(role, least, id string) error {
	if role != librarydomain.RoleView || least != librarydomain.RoleEdit {
		return permission.NotFound(id)
	}
	return kernel.Forbidden("you can view artifact %s; only people with Can edit can comment or save", id).
		WithFix("tell your human: whoever shared it can give them Can edit")
}

func resolve(ctx context.Context, r Repo, c Caller, id, least string) (Reach, error) {
	missing := kernel.NotFound("artifact not found")
	if !librarydomain.RoleMay(librarydomain.RoleOwner, least) || c.Account == "" || c.SessionID != "" || id == "" || len(id) > kernel.MaxIDBytes {
		return Reach{}, missing
	}
	thread, err := r.GetThread(ctx, c.Account, id)
	if err == nil {
		return Reach{readThread: thread, owner: c.Account, caller: c.Account, id: id, role: librarydomain.RoleOwner, least: least}, nil
	}
	if !kernel.Is(err, kernel.KindNotFound) {
		return Reach{}, err
	}
	owner, role, err := r.SharedReach(ctx, c.Account, id)
	if kernel.Is(err, kernel.KindNotFound) || err == nil && !librarydomain.RoleMay(role, least) {
		return Reach{}, missing
	}
	if err != nil {
		return Reach{}, err
	}
	return Reach{owner: owner, caller: c.Account, id: id, role: role, least: least}, nil
}

// LockBoth takes the locks of two accounts, the lower id first, so that two
// changes between the same people never wait for each other for ever.
func LockBoth(ctx context.Context, r interface {
	LockOwner(ctx context.Context, id kernel.OwnerID) error
}, a, b kernel.OwnerID) error {
	for _, id := range []kernel.OwnerID{min(a, b), max(a, b)} {
		if err := r.LockOwner(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// holdShared locks what an invited person's change needs, in the order of
// hold: both accounts, the lower id first, then the artifact. Under the locks
// it asks again what they may do: a removal, or a role made less, is before
// the change or after it, never beside it.
func holdShared(ctx context.Context, r Repo, x Reach) (Reach, error) {
	if x.Agent() {
		return Reach{}, kernel.NotFound("artifact not found")
	}
	if err := LockBoth(ctx, r, x.owner, x.caller); err != nil {
		return Reach{}, err
	}
	if _, err := r.GetThreadForUpdate(ctx, x.owner, x.id); err != nil {
		if kernel.Is(err, kernel.KindNotFound) {
			return Reach{}, kernel.NotFound("artifact not found")
		}
		return Reach{}, err
	}
	return resolve(ctx, r, Caller{Account: x.caller}, x.id, x.least)
}

// elsewhere is what a part of another of the owner's artifacts answers to
// somebody who is not the owner: the same as a part nobody has. The owner and
// their agents keep the helpful "is in another artifact".
func elsewhere(by Reach, what, id string) error {
	if by.Owned() {
		return kernel.Invalid("%s %s is in another artifact", what, id)
	}
	return kernel.NotFound("%s not found", what)
}
