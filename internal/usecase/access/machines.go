package access

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// Machines lists the owner's machines that are not removed.
func (s *Service) Machines(ctx context.Context, owner kernel.OwnerID) (MachineList, error) {
	rows, err := s.store.ListMachines(ctx, owner)
	if err != nil {
		return MachineList{}, err
	}
	out := MachineList{Machines: []Machine{}}
	for _, m := range rows {
		out.Machines = append(out.Machines, Machine{ID: m.ID, Name: m.Name, CreatedAt: kernel.Millis(m.CreatedAt),
			LastSeenAt: kernel.Millis(m.LastSeenAt), Sessions: m.Sessions})
	}
	return out, nil
}

// pairedName chooses a free name while the account is locked.
func pairedName(ctx context.Context, r Repo, owner kernel.OwnerID, base string) (string, error) {
	machines, err := r.ListMachines(ctx, owner)
	if err != nil {
		return "", err
	}
	name := base
	for n := 2; ; n++ {
		taken := false
		for _, m := range machines {
			if !m.Removed() && strings.EqualFold(m.Name, name) {
				taken = true
				break
			}
		}
		if !taken {
			return name, nil
		}
		suffix := " " + strconv.Itoa(n)
		name = strings.TrimSpace(kernel.ClipChars(base, maxName-len(suffix))) + suffix
	}
}

// RenameMachine changes a machine's display name. Two computers with one
// name cannot be told apart in the list, so a name another one has is refused.
func (s *Service) RenameMachine(ctx context.Context, owner kernel.OwnerID, id, name string) error {
	name = clipName(name)
	if name == "" {
		return kernel.Invalid("the name is empty")
	}
	return s.changeMachine(ctx, owner, id, func(r Repo, _ time.Time) ([]EndedAccess, error) {
		if err := r.LockOwner(ctx, owner); err != nil {
			return nil, err
		}
		others, err := r.ListMachines(ctx, owner)
		if err != nil {
			return nil, err
		}
		for _, o := range others {
			if o.ID != id && !o.Removed() && strings.EqualFold(o.Name, name) {
				return nil, kernel.Conflict("another computer is already called %s", o.Name)
			}
		}
		return nil, r.RenameMachine(ctx, owner, id, name)
	})
}

// RemoveMachine stops the machine's keys at once, revokes its sessions and
// ends what it and they were given: their grants go, their open questions, access requests
// and publish requests close unanswered and artifact rules naming it clear.
// What it showed stays.
func (s *Service) RemoveMachine(ctx context.Context, owner kernel.OwnerID, id string) error {
	return s.changeMachine(ctx, owner, id, func(r Repo, now time.Time) ([]EndedAccess, error) {
		return removeMachine(ctx, r, owner, id, now)
	})
}

func removeMachine(ctx context.Context, r Repo, owner kernel.OwnerID, id string, now time.Time) ([]EndedAccess, error) {
	// Under the machine's request lock, taken first: an owner allowing
	// its request, one of its sessions asking, or a new session key at
	// the same moment either sees it removed or commits first and is
	// ended here.
	if err := r.LockRequests(ctx, owner, id); err != nil {
		return nil, err
	}
	if err := r.RemoveMachine(ctx, owner, id, now); err != nil {
		return nil, err
	}
	if err := r.RevokeMachineSessions(ctx, owner, id, now); err != nil {
		return nil, err
	}
	return r.EndMachineAccess(ctx, owner, id, now)
}

// changeMachine runs change on a machine that isn't removed, in one
// transaction, with a machine event and an event for each access it ended.
func (s *Service) changeMachine(ctx context.Context, owner kernel.OwnerID, id string, change func(Repo, time.Time) ([]EndedAccess, error)) error {
	batch := s.pub.Batch()
	return eventlog.InTx(ctx, batch, s.store.InTx, func(r Repo) error {
		m, err := r.GetMachine(ctx, owner, id)
		if err != nil {
			return err
		}
		if m.Removed() {
			return kernel.NotFound("machine %s was removed", id)
		}
		now := s.clock.Now()
		ended, err := change(r, now)
		if err != nil {
			return err
		}
		if err := appendEnded(ctx, batch, r, owner, ended, now); err != nil {
			return err
		}
		_, err = batch.Append(ctx, r, eventlogdomain.Event{Owner: owner, Kind: eventlogdomain.EventMachineChanged, RefID: id, At: now})
		return err
	})
}

// RevokeSession stops one agent session's key: the owner revokes it, or its
// program ends and says so.
func (s *Service) RevokeSession(ctx context.Context, owner kernel.OwnerID, id string) error {
	batch := s.pub.Batch()
	return eventlog.InTx(ctx, batch, s.store.InTx, func(r Repo) error {
		as, err := r.GetAgentSession(ctx, owner, id)
		if err != nil {
			return err
		}
		// Before the session's row, in the order minting and removing the
		// machine take them, so they can't deadlock.
		if err := r.LockRequests(ctx, owner, as.MachineID); err != nil {
			return err
		}
		now := s.clock.Now()
		revoked, err := r.RevokeAgentSession(ctx, owner, id, now)
		if err != nil || !revoked {
			return err // revoked already, and its access ended then
		}
		// Revoking is final (its agent session id gets no new key on this
		// machine), and what the session was given and still asks ends with it.
		ended, err := r.EndSessionAccess(ctx, owner, id, now)
		if err != nil {
			return err
		}
		if err := appendEnded(ctx, batch, r, owner, ended, now); err != nil {
			return err
		}
		_, err = batch.Append(ctx, r, eventlogdomain.Event{Owner: owner, Kind: eventlogdomain.EventMachineChanged, RefID: as.MachineID, At: now})
		return err
	})
}

// appendEnded appends an event for each grant removed or request closed, and
// writes what agents may no longer do, and each question closed without an
// answer, into the artifact's trace.
func appendEnded(ctx context.Context, batch *eventlog.Batch, r Repo, owner kernel.OwnerID, ended []EndedAccess, now time.Time) error {
	for _, e := range ended {
		ev := eventlogdomain.Event{Owner: owner, Kind: e.Kind, ThreadID: e.ArtifactID, RefID: e.RefID, SessionID: e.SessionID, At: now}
		if _, err := batch.Append(ctx, r, ev); err != nil {
			return err
		}
		line, ok := endedLine(ev, e.QuestionNo)
		if !ok {
			continue
		}
		if err := line.Check(); err != nil {
			return err
		}
		if err := r.AddTrace(ctx, line); err != nil {
			return err
		}
	}
	return nil
}

// endedLine is the line of the trace for an event of appendEnded; false for a
// request, which changed nothing about the artifact.
func endedLine(e eventlogdomain.Event, questionNo int) (librarydomain.TraceLine, bool) {
	if e.Kind != eventlogdomain.EventQuestionChanged {
		return librarydomain.AccessLine(e)
	}
	l := librarydomain.TraceLine{Owner: e.Owner, ArtifactID: e.ThreadID, By: librarydomain.ByPerson(e.Owner),
		Action: librarydomain.TraceDismissed, QuestionNo: questionNo, At: e.At}
	return l.About(librarydomain.SubjectQuestion, e.RefID), true
}

// maxListedSessions bounds the list of sessions. EndAgents ends the ones past
// it with their machine.
const maxListedSessions = 1000

// Sessions lists live agent sessions, most recently used first.
func (s *Service) Sessions(ctx context.Context, owner kernel.OwnerID) (SessionList, error) {
	rows, err := s.store.ListAgentSessions(ctx, owner, maxListedSessions)
	if err != nil {
		return SessionList{}, err
	}
	out := SessionList{Sessions: []Session{}}
	for _, r := range rows {
		out.Sessions = append(out.Sessions, Session{ID: r.ID, MachineID: r.MachineID, Machine: r.MachineName, Agent: r.Agent,
			Cwd: r.Cwd, Repo: r.Repo, CreatedAt: kernel.Millis(r.CreatedAt), LastUsedAt: kernel.Millis(r.LastUsedAt)})
	}
	return out, nil
}

// unusedSessionsKept is how long a session that left nothing behind outlives
// its last use, and maxCleaned how many of them one clean-up deletes.
const (
	unusedSessionsKept = 90 * 24 * time.Hour
	maxCleaned         = 1000
)

// CleanSessions deletes agent sessions that were not used for long and that
// nothing refers to; the server runs it now and then.
func (s *Service) CleanSessions(ctx context.Context) (int, error) {
	return s.store.DeleteUnusedSessions(ctx, s.clock.Now().Add(-unusedSessionsKept), maxCleaned)
}

// CountActiveSessions counts matching sessions used at or after since that have not ended.
func (s *Service) CountActiveSessions(ctx context.Context, owner kernel.OwnerID, since time.Time, readers permissiondomain.ReaderSet) (int, error) {
	if !readers.All && len(readers.Machines) == 0 && len(readers.Sessions) == 0 {
		return 0, nil
	}
	return s.store.CountActiveSessions(ctx, owner, since, readers)
}

// Session returns an agent session (for display and checks).
func (s *Service) Session(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.AgentSession, error) {
	return s.store.GetAgentSession(ctx, owner, id)
}

// SessionNamed returns an agent session and its machine's name, "" when the
// machine is gone.
func (s *Service) SessionNamed(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.AgentSession, string, error) {
	return s.store.GetAgentSessionNamed(ctx, owner, id)
}

// MachineName is a machine's name, for notifications.
func (s *Service) MachineName(ctx context.Context, owner kernel.OwnerID, id string) (string, error) {
	m, err := s.store.GetMachine(ctx, owner, id)
	if err != nil {
		return "", err
	}
	return m.Name, nil
}

// EndAgents revokes every agent session of owner and removes every machine,
// for an account an admin disabled: their keys stop for good, and enabling
// the account again needs new pairings. Content stays.
func (s *Service) EndAgents(ctx context.Context, owner kernel.OwnerID) error {
	var errs []error
	keep := func(err error) {
		if err != nil && !kernel.Is(err, kernel.KindNotFound) {
			errs = append(errs, err)
		}
	}
	sessions, err := s.store.ListAgentSessions(ctx, owner, maxListedSessions)
	keep(err)
	for _, x := range sessions {
		keep(s.RevokeSession(ctx, owner, x.ID))
	}
	machines, err := s.store.ListMachines(ctx, owner)
	keep(err)
	for _, m := range machines {
		if !m.Removed() {
			keep(s.RemoveMachine(ctx, owner, m.ID))
		}
	}
	return errors.Join(errs...)
}
