package library

// Which artifact a question goes to, and the version it brings.

import "context"

// plannedAsk is a question and the decision version it gets, if any.
type plannedAsk struct {
	in       AskInput
	decision *postPlan
}

// placedAsk is a question, the locked thread it goes to and the question it
// replaces, if any.
type placedAsk struct {
	in       AskInput
	at       placed
	replaced *Question
	posted   bool // the decision already saved the thread in this transaction
}

// placeAsk finds and locks the thread of a question that brings no version.
func (s *Service) placeAsk(ctx context.Context, r Repo, a Actor, g *gate, in AskInput) (placedAsk, error) {
	threadID, replaced, err := s.askTarget(ctx, r, a, g, in)
	if err != nil {
		return placedAsk{}, err
	}
	to := askThread(in, threadID, g)
	if err := holdAsker(ctx, r, a, to.id == ""); err != nil {
		return placedAsk{}, err
	}
	at, err := s.place(ctx, r, a, to)
	return placedAsk{in: in, at: at, replaced: replaced}, err
}

// postDecision posts the decision version planned for the question, if
// any, in the question's own transaction: an ask that is refused, because the
// owner answered the question it replaces, leaves no version behind. It
// returns the question as asked about that version. The machine and the
// thread stay locked until the transaction ends, so the question goes to the
// thread as the version left it, without looking either up again.
func (s *Service) postDecision(ctx context.Context, r Repo, rec *recorder, a Actor, g *gate, ask plannedAsk) (placedAsk, error) {
	in := ask.in
	if ask.decision == nil {
		return s.placeAsk(ctx, r, a, g, in)
	}
	threadID, replaced, err := s.askTarget(ctx, r, a, g, in)
	if err != nil {
		return placedAsk{}, err
	}
	pl := *ask.decision
	pl.target.id, pl.target.gate = threadID, g
	// The question comes next in this transaction, and its machine is locked
	// before the artifact.
	if err := holdAsker(ctx, r, a, threadID == ""); err != nil {
		return placedAsk{}, err
	}
	at, err := s.postThread(ctx, r, a, pl)
	if err != nil {
		return placedAsk{}, err
	}
	posted, err := s.postTo(ctx, r, rec, a, at, pl)
	if err != nil {
		return placedAsk{}, err
	}
	in.ThreadID, in.PostID, in.NewThread = posted.ThreadID, posted.PostID, false
	return placedAsk{in: in, at: at, replaced: replaced, posted: true}, nil
}
