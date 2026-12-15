package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Reviews and taking answers back (R32, ADR-0006). A review is a question
// answered with a verdict. The owner can take back a reply until the agent
// picks it up: `wait` handing over an answer, or the agent acknowledging its
// inbox, is the pick-up.

// answerQuestion closes q with the owner's answer: a verdict for a review, a
// choice or text otherwise.
func answerQuestion(q *Question, in spec.AnswerInput, now time.Time) error {
	if q.Review && in.Choice != "" {
		return kernel.Invalid("question %s asks for your OK, not a choice", q.ID).
			WithFix("answer it with verdict %q or %q", spec.VerdictApprove, spec.VerdictRequestChanges)
	}
	if q.Review || in.Verdict != "" {
		return q.Decide(in.Verdict, now)
	}
	return q.Answer(in.Choice, in.Text, now)
}

// TakeBack removes a reply the agent has not picked up yet; an answer opens
// its question again. Once the agent has it, it stays: the owner sends a new
// reply instead. A verdict changed the thread's status, so the owner changes
// the status instead.
func (s *Service) TakeBack(ctx context.Context, owner kernel.OwnerID, id string) error {
	now := s.clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		rep, err := r.GetReply(ctx, owner, id)
		if err != nil {
			return err
		}
		switch {
		case rep.Kind == spec.ReplyVerdict:
			return kernel.Conflict("a verdict can't be taken back").WithFix("set the thread's status instead")
		case rep.DeliveredAt != nil:
			return pickedUp(id)
		}
		t, err := r.GetThread(ctx, owner, rep.ThreadID)
		if err != nil {
			return err
		}
		// The question first: it locks the thread, the order adopting a
		// thread takes too.
		if err := s.reopen(ctx, r, rec, t, rep, now); err != nil {
			return err
		}
		taken, err := r.TakeBackReply(ctx, owner, id)
		if err != nil {
			return err
		}
		if !taken {
			return pickedUp(id)
		}
		_, err = rec.add(ctx, ownerEvent(owner, spec.EventReplyTakenBack, t, rep.ID, now))
		return err
	})
}

// reopen opens the question an answer answered, if rep is one.
func (s *Service) reopen(ctx context.Context, r Repo, rec *recorder, t *Thread, rep *Reply, now time.Time) error {
	if rep.Kind != spec.ReplyAnswer || rep.QuestionID == "" {
		return nil
	}
	q, err := r.GetQuestion(ctx, rep.Owner, rep.QuestionID)
	if err != nil {
		return err
	}
	if err := q.Reopen(); err != nil {
		return err
	}
	if err := r.UpdateQuestion(ctx, q); err != nil {
		return err
	}
	_, err = rec.add(ctx, ownerEvent(rep.Owner, spec.EventQuestionChanged, t, q.ID, now))
	return err
}

// pickedUp is the error for taking back a reply the agent already has.
func pickedUp(id string) error {
	return kernel.Conflict("the agent already picked up reply %s", id).WithFix("send a new reply instead")
}

// pickUp marks the answer `wait` hands over delivered, so it can no longer
// be taken back. False means the owner took it back first.
func (s *Service) pickUp(ctx context.Context, a Actor, rep *Reply) (bool, error) {
	if rep.DeliveredAt != nil {
		return true, nil
	}
	now := s.clock.Now()
	marked := false
	err := s.tx(ctx, func(r Repo, rec *recorder) error {
		var err error
		if marked, err = r.MarkReplyDelivered(ctx, a.Owner, rep.ID, now); err != nil || !marked {
			return err
		}
		_, err = rec.add(ctx, s.event(a, spec.EventReplyDelivered, rep.ThreadID, rep.ID, now))
		return err
	})
	if err == nil && marked {
		rep.DeliveredAt = &now
	}
	return marked, err
}
