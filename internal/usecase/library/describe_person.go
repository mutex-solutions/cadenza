package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// describePerson fills in the invited person who answered, wrote or put a
// version back, and what they did, as the trace names it. It leaves both empty
// for what the owner did, and for all but one reply of a send: the owner hears
// of a send once, of its verdict when it has one.
func (s *Service) describePerson(ctx context.Context, e eventlogdomain.Event, info *EventInfo) error {
	if e.Kind == eventlogdomain.EventArtifactPublished {
		if e.RefID == e.ThreadID {
			return nil // agents may see it again: no version
		}
		p, err := s.store.GetPost(ctx, e.Owner, e.RefID)
		if err != nil {
			return err
		}
		if p.Author != "" {
			return s.describeWriter(ctx, info, p.Author, p.AuthorAgent, p.action())
		}
		return nil
	}
	rep, err := s.store.GetReply(ctx, e.Owner, e.RefID)
	if err != nil || rep.Author == "" {
		return err
	}
	if rep.SendID != "" {
		all, err := s.store.ListReplies(ctx, e.Owner, rep.ThreadID)
		if err != nil {
			return err
		}
		if leading(all, rep) != rep.ID {
			return nil
		}
	}
	return s.describeWriter(ctx, info, rep.Author, rep.AuthorAgent, replyAction(rep))
}

func (s *Service) describeWriter(ctx context.Context, info *EventInfo, person kernel.OwnerID, agent, action string) error {
	info.Did = action
	if agent == "" {
		info.Person = person
		return nil
	}
	name, err := s.store.PersonName(ctx, person)
	if err != nil {
		return err
	}
	info.Agent, info.Machine = MemberAgentLabel(agent, name.Handle), ""
	return nil
}

// leading is the reply that stands for the send rep came with.
func leading(all []Reply, rep *Reply) string {
	first := ""
	for i := range all {
		r := &all[i]
		if r.SendID != rep.SendID || r.Author != rep.Author {
			continue
		}
		if r.Verdict != "" {
			return r.ID
		}
		if first == "" || r.Kind == librarydomain.ReplyAnswer && !answers(all, first) {
			first = r.ID
		}
	}
	return first
}

func answers(all []Reply, id string) bool {
	for i := range all {
		if all[i].ID == id {
			return all[i].Kind == librarydomain.ReplyAnswer
		}
	}
	return false
}
