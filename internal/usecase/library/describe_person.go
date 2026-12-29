package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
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
			return s.describeWriter(ctx, e.Owner, info, p.Author, p.AuthorAgent, p.action())
		}
		return nil
	}
	rep, err := s.store.GetReply(ctx, e.Owner, e.RefID)
	if err != nil || rep.Author == "" {
		return err
	}
	if rep.SendID != "" {
		if first, err := s.store.SendSpeaker(ctx, rep); err != nil || first != rep.ID {
			return err
		}
	}
	return s.describeWriter(ctx, e.Owner, info, rep.Author, rep.AuthorAgent, replyAction(rep))
}

func (s *Service) describeWriter(ctx context.Context, reader kernel.OwnerID, info *EventInfo, person kernel.OwnerID, agent, action string) error {
	info.Did = action
	if agent == "" {
		info.Person = person
		return nil
	}
	name, err := s.store.PersonName(ctx, reader, person)
	if err != nil {
		return err
	}
	info.Agent, info.Machine = memberAgentWho(agent, name.Handle), ""
	return nil
}
