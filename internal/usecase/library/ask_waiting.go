package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// nowWaiting marks the open question prev when the agent that asked it says
// now that it is blocked: the retry id leaves that out, so it isn't asked twice.
// A session that may no longer write to the artifact changes nothing: its call
// answers only that the question was asked.
func (s *Service) nowWaiting(ctx context.Context, a Actor, in AskInput, prev *Question) error {
	if !in.Waiting || prev.Waiting || !prev.Open() {
		return nil
	}
	err := s.checked(ctx, a, prev.ThreadID, func(g *gate) error {
		return s.tx(ctx, func(r Repo, rec *recorder) error {
			t, err := getThreadForUpdate(ctx, r, a, prev.ThreadID)
			if err != nil {
				return err
			}
			h, err := mayWrite(g, a, t, prev.ThreadID)
			if err != nil {
				return err
			}
			if err := stillEditable(ctx, r, a, h, t); err != nil {
				return err
			}
			return s.markWaiting(ctx, r, rec, a, prev.ID)
		})
	})
	if kernel.Is(err, kernel.KindForbidden) || kernel.Is(err, kernel.KindNotFound) {
		return nil
	}
	return err
}

// markWaiting marks the question while it is open. The caller holds its artifact.
func (s *Service) markWaiting(ctx context.Context, r Repo, rec *recorder, a Actor, id string) error {
	q, err := r.GetQuestion(ctx, a.Owner, id)
	if err != nil || !q.Open() || q.Waiting {
		return err
	}
	q.Waiting = true
	if err := r.UpdateQuestion(ctx, q); err != nil {
		return err
	}
	_, err = rec.add(ctx, s.event(a, eventlogdomain.EventQuestionChanged, q.ThreadID, q.ID, s.clock.Now()))
	return err
}
