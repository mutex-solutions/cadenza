package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// Corrections: a second answer to a question whose first answer the agent
// already has. The question stays answered, and the new answer is only for the
// session that got the first one: the inbox, wait and acknowledgements all
// follow that. The session that made the thread, when the answer was for
// another one, reads the last answer that was picked up, as history. Nothing
// marks a correction in storage: it is an answer with an earlier one to the
// same question.

// correctable returns the answer to q that in corrects, or nil when in is a
// first answer. It is called with t and its machine locked (hold), so
// meanwhile no other answer can arrive and nobody can end the session.
func correctable(ctx context.Context, r Repo, w held, q *Question, in AnswerInput, now time.Time) (*Reply, error) {
	if !in.Again {
		return nil, nil
	}
	if q.Status != librarydomain.QuestionAnswered {
		return nil, kernel.Conflict("question %s is %s, so there is no answer to correct", q.ID, q.Status)
	}
	prev, err := r.AnswerFor(ctx, q.Owner, q.ID)
	if err != nil {
		return nil, err
	}
	if err := mayChange(w.by, prev); err != nil {
		return nil, err
	}
	if prev.DeliveredAt == nil {
		return nil, kernel.Conflict("the agent doesn't have your last answer yet").WithFix("take it back and answer again")
	}
	ended, err := sessionEnded(ctx, r.GetAgentSession, q.Owner, prev.SessionID, now)
	if err != nil {
		return nil, err
	}
	if ended {
		return nil, kernel.Conflict("the agent session that got your answer has ended, so it can't get a new one").
			WithFix("add a comment instead, and choose the agent that gets it")
	}
	still, err := writes(ctx, r, w.t, now, prev.SessionID)
	if err != nil {
		return nil, err
	}
	if !still {
		return nil, kernel.Conflict("the agent session that got your answer can't edit this artifact any more, so it can't get a new one").
			WithFix("add a comment instead, and choose the agent that gets it")
	}
	return prev, nil
}

// findSession is Sessions.Session, or in a transaction Repo.GetAgentSession.
type findSession func(ctx context.Context, owner kernel.OwnerID, id string) (*accessdomain.AgentSession, error)

// sessionEnded says whether an agent session's key stopped working: revoked,
// also with its machine, or expired (AgentSession.Usable). An expired one is
// live again when the agent resumes it.
func sessionEnded(ctx context.Context, find findSession, owner kernel.OwnerID, id string, now time.Time) (bool, error) {
	as, err := find(ctx, owner, id)
	if kernel.Is(err, kernel.KindNotFound) {
		return true, nil
	}
	return err == nil && !as.Usable(now), err
}

// currentAnswer is q's answer as it stands for session a, or nil when it has
// none: mine when it is for a, which then also made the artifact or not. A
// session that ended since its key was checked is refused its own answer.
func (s *Service) currentAnswer(ctx context.Context, a Actor, q *Question) (rep *Reply, mine, made bool, err error) {
	if q == nil || q.Status != librarydomain.QuestionAnswered {
		return nil, false, false, nil
	}
	w, err := s.store.WaitedAnswer(ctx, q.Owner, q.ID, liveSince(s.clock.Now()))
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, false, false, nil
	}
	if err != nil {
		return nil, false, false, err
	}
	mine = w.SessionID == a.SessionID
	if mine && !w.Live {
		return nil, false, false, permission.SessionEnded()
	}
	w.inbox = &InboxQuestion{FirstAnswerSeq: &w.FirstSeq}
	return &w.Reply, mine, w.Made, nil
}

// answerAsHistory is what a session that rep, a question's answer, is not
// for reads instead: rep once it was picked up, else the answer it corrects.
// It is nil when there is neither. Its files and attached artifacts are left
// out: they went to one session only.
func (s *Service) answerAsHistory(ctx context.Context, rep *Reply) (*Reply, error) {
	if rep == nil {
		return nil, nil
	}
	if rep.DeliveredAt != nil {
		return wordsOnly(rep), nil
	}
	prev, err := s.store.AnswerBefore(ctx, rep)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	prev.inbox = rep.inbox // the same question's first answer
	return wordsOnly(prev), nil
}

// wordsOnly is a copy of rep without what only its own session gets.
func wordsOnly(rep *Reply) *Reply {
	words := *rep
	words.Files, words.Artifacts = nil, nil
	return &words
}

// isHistory says whether rep, addressed to another session, was picked up in
// a thread a made, or answers a question a asked and the owner sent to that
// other one. Acknowledging it changes nothing.
func isHistory(ctx context.Context, r Repo, a Actor, rep *Reply) (bool, error) {
	if rep.DeliveredAt == nil {
		return false, nil
	}
	if rep.QuestionID != "" {
		q, err := r.GetQuestion(ctx, a.Owner, rep.QuestionID)
		if err != nil && !kernel.Is(err, kernel.KindNotFound) {
			return false, err
		}
		if err == nil && q.SessionID == a.SessionID {
			return true, nil
		}
	}
	t, err := r.GetThread(ctx, a.Owner, rep.ThreadID)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	return err == nil && t.owns(a), err
}

// earlierAnswer returns the sequence of an earlier answer, if any. The
// inbox and a wait already have the first sequence; others look it up.
func earlierAnswer(ctx context.Context, r Repo, rep *Reply) (*int64, error) {
	if rep.Kind != librarydomain.ReplyAnswer || rep.QuestionID == "" {
		return nil, nil
	}
	if q := rep.inbox; q != nil {
		if q.FirstAnswerSeq != nil && *q.FirstAnswerSeq < rep.Seq {
			return q.FirstAnswerSeq, nil
		}
		return nil, nil
	}
	prev, err := r.AnswerBefore(ctx, rep)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &prev.Seq, nil
}

// checkAnswerSpot checks the part an answer points at: only a request for
// changes has one, and it is on the version reviewed, postID.
func checkAnswerSpot(ctx context.Context, r Repo, owner kernel.OwnerID, postID string, in AnswerInput) error {
	if in.Spot == nil {
		return nil
	}
	if in.Verdict != librarydomain.VerdictRequestChanges || postID == "" {
		return kernel.Invalid("a spot goes with a request for changes to a version").
			WithFix("answer the version's review with verdict %q", librarydomain.VerdictRequestChanges)
	}
	p, err := r.GetPost(ctx, owner, postID)
	if err != nil {
		return err
	}
	return checkSpot(in.Spot, p)
}
