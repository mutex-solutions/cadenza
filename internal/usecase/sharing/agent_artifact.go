package sharing

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// agentOwner uses the same two permission checks as opening, without keeping
// a draft, asking for access or recording a read of the content.
func (s *Service) agentOwner(ctx context.Context, a library.Actor, id string) (kernel.OwnerID, error) {
	if a.Owner == "" || a.SessionID == "" || id == "" || len(id) > kernel.MaxIDBytes {
		return "", missingShare()
	}
	err := s.d.Artifacts.CheckRead(ctx, a, id)
	if err == nil {
		return a.Owner, nil
	}
	if kernel.Is(err, kernel.KindForbidden) {
		return "", missingShare()
	}
	if !kernel.Is(err, kernel.KindNotFound) {
		return "", err
	}
	x, err := s.d.Artifacts.Resolve(ctx, library.Caller{Account: a.Owner, SessionID: a.SessionID}, id, librarydomain.RoleView)
	if kernel.Is(err, kernel.KindNotFound) {
		return "", missingShare()
	}
	return x.Owner(), err
}

// A grant or membership can end while we read the participants and trace.
func (s *Service) recheckAgentOwner(ctx context.Context, a library.Actor, id string, owner kernel.OwnerID) error {
	current, err := s.agentOwner(ctx, a, id)
	if err != nil {
		return err
	}
	if current != owner {
		return missingShare()
	}
	return nil
}

// Participant leaves out profile text, contact history and account ids.
type Participant struct{ Handle, Role string }

// AgentPeople returns the owner and accepted participants on readable work.
func (s *Service) AgentPeople(ctx context.Context, a library.Actor, id string) ([]Participant, error) {
	owner, err := s.agentOwner(ctx, a, id)
	if err != nil {
		return nil, err
	}
	people, _, err := s.participants(ctx, a.Owner, owner, id)
	if err != nil {
		return nil, err
	}
	if err := s.recheckAgentOwner(ctx, a, id, owner); err != nil {
		return nil, err
	}
	return people, nil
}

// participants are the owner and who is in, each by the handle viewer knows.
func (s *Service) participants(ctx context.Context, viewer, owner kernel.OwnerID, id string) ([]Participant, map[kernel.OwnerID]*Person, error) {
	rows, err := s.d.Store.ListSharePeople(ctx, owner, id)
	if err != nil {
		return nil, nil, err
	}
	ids := []kernel.OwnerID{owner}
	out := []Participant{{Role: librarydomain.RoleOwner}}
	for _, row := range rows {
		if !row.Closed && row.State == librarydomain.ShareIn {
			ids = append(ids, row.Person)
			out = append(out, Participant{Role: row.Role})
		}
	}
	profiles, err := s.d.Store.Profiles(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	away, err := s.d.Store.MovedAway(ctx, viewer)
	if err != nil {
		return nil, nil, err
	}
	named := make(map[kernel.OwnerID]*Person, len(ids))
	for i, who := range ids {
		out[i].Handle = profiles[who].Handle
		if was, moved := away[who]; moved {
			out[i].Handle = was
		}
		named[who] = &Person{Handle: out[i].Handle}
	}
	return out, named, nil
}

// AgentTrace names only current participants, not pending invitations,
// private links, sessions, agents' chosen names or people who left.
func (s *Service) AgentTrace(ctx context.Context, a library.Actor, id string, before int64, limit int) (TracePage, error) {
	owner, err := s.agentOwner(ctx, a, id)
	if err != nil {
		return TracePage{}, err
	}
	_, named, err := s.participants(ctx, a.Owner, owner, id)
	if err != nil {
		return TracePage{}, err
	}
	rows, next, err := traceRows(ctx, s.d.Store.ListAgentTrace, owner, id, before, limit)
	if err != nil {
		return TracePage{}, err
	}
	if err := s.recheckAgentOwner(ctx, a, id, owner); err != nil {
		return TracePage{}, err
	}
	out := TracePage{Lines: make([]TraceEntry, 0, len(rows)), Next: next}
	for _, l := range rows {
		who := l.By.ForPerson
		if l.By.Kind == librarydomain.ActorPerson {
			who = kernel.OwnerID(l.By.ID)
		}
		e := TraceEntry{Seq: l.Seq, At: kernel.Millis(l.At), ByKind: l.By.Kind, Person: named[who], Version: l.Version, Question: l.QuestionNo, RoleFrom: l.RoleFrom, RoleTo: l.RoleTo}
		e.Action, e.Change = librarydomain.ReadTraced(l.Action)
		if l.SubjectKind == librarydomain.SubjectPerson {
			e.About = named[kernel.OwnerID(l.SubjectID)]
		}
		out.Lines = append(out.Lines, e)
	}
	return out, nil
}
