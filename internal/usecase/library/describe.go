package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// EventInfo is what a notification about an event needs: who and where, and
// the short title the agent chose. Never the work itself (plan §11).
type EventInfo struct {
	ThreadID     string
	ThreadStatus string
	Agent        string // display name, e.g. "Claude Code"
	Machine      string
	Title        string // the agent's notify title, post title or thread title
	Waiting      bool   // a question the agent is blocked on
	Review       bool   // a question that asks for the owner's OK
	FirstPost    bool
}

// Describe looks up what an event is about. For an access request, the
// agent and machine are the requester's, and the title is left out: the
// artifact's title is not the agent's to show, and its reason is unverified.
func (s *Service) Describe(ctx context.Context, e eventlogdomain.Event) (EventInfo, error) {
	if e.Kind == eventlogdomain.EventAccessRequested {
		return s.describeRequester(ctx, e)
	}
	row, err := s.store.GetThreadRow(ctx, e.Owner, e.ThreadID)
	if err != nil {
		return EventInfo{}, err
	}
	info := EventInfo{ThreadID: row.ID, ThreadStatus: row.Status, Agent: accessdomain.AgentLabel(row.Agent), Machine: row.MachineName, Title: row.Title}
	switch e.Kind {
	case spec.EventQuestionAsked:
		q, err := s.store.GetQuestion(ctx, e.Owner, e.RefID)
		if err != nil {
			return info, err
		}
		info.Waiting, info.Review = q.Waiting, q.Review
		if q.NotifyTitle != "" {
			info.Title = q.NotifyTitle
		}
	case spec.EventPostAdded:
		p, err := s.store.GetPost(ctx, e.Owner, e.RefID)
		if err != nil {
			return info, err
		}
		info.FirstPost = p.Seq == 1
		if p.Title != "" {
			info.Title = p.Title
		}
	}
	return info, nil
}

// describeRequester is who asked to read an artifact.
func (s *Service) describeRequester(ctx context.Context, e eventlogdomain.Event) (EventInfo, error) {
	as, err := s.sessions.Session(ctx, e.Owner, e.SessionID)
	if err != nil {
		return EventInfo{}, err
	}
	machine, err := s.sessions.MachineName(ctx, e.Owner, as.MachineID)
	if err != nil {
		return EventInfo{}, err
	}
	return EventInfo{ThreadID: e.ThreadID, Agent: accessdomain.AgentLabel(as.Agent), Machine: machine}, nil
}
