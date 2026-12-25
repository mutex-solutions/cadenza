package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Corrections: a second answer to a question whose first answer the agent
// already has. The question stays answered, and the new answer is only for the
// session that got the first one, also once another session holds the thread:
// the inbox, wait and acknowledgements all follow that. The session that holds
// the thread now reads the last answer that was picked up, as history. Nothing
// marks a correction in storage: it is an answer with an earlier one to the
// same question.

// correctable returns the answer to q that in corrects, or nil when in is a
// first answer. It is called with t and its machine locked (hold), so
// meanwhile no other answer can arrive and nobody can end the session.
func correctable(ctx context.Context, r Repo, t *Thread, q *Question, in AnswerInput, now time.Time) (*Reply, error) {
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
	if prev.DeliveredAt == nil {
		return nil, kernel.Conflict("the agent doesn't have your last answer yet").WithFix("take it back and answer again")
	}
	still, err := writes(ctx, r, t, prev.SessionID)
	if err != nil {
		return nil, err
	}
	if !still {
		return nil, kernel.Conflict("another agent session continued this work, and it never got your first answer").
			WithFix("add a comment to the artifact instead: it goes to the session that has the work now")
	}
	ended, err := sessionEnded(ctx, r.GetAgentSession, q.Owner, prev.SessionID, now)
	if err != nil {
		return nil, err
	}
	if ended {
		return nil, kernel.Conflict("the agent session that got your answer has ended, so it can't get a new one").
			WithFix("add a comment instead: if a session continues this work, it gets it")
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

// currentAnswer is q's answer as it stands, or nil when it has none.
func (s *Service) currentAnswer(ctx context.Context, q *Question) (*Reply, error) {
	if q == nil || q.Status != librarydomain.QuestionAnswered {
		return nil, nil
	}
	rep, err := s.store.AnswerFor(ctx, q.Owner, q.ID)
	if kernel.Is(err, kernel.KindNotFound) {
		return nil, nil
	}
	return rep, err
}

// answerAsHistory is what a session that rep, a question's answer, is not
// for reads instead: rep once it was picked up, else the answer it corrects.
// It is nil when there is neither: the thread changed hands just now. Its
// files and attached artifacts are left out: they went to one session only.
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
	return wordsOnly(prev), nil
}

// wordsOnly is a copy of rep without what only its own session gets.
func wordsOnly(rep *Reply) *Reply {
	words := *rep
	words.Files, words.Artifacts = nil, nil
	return &words
}

// isHistory says whether rep, addressed to another session, was picked up in
// a thread a holds now, or answers a question a asked and the owner sent to
// that other one. Acknowledging it changes nothing.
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
// inbox already has the first sequence; a single wait looks it up instead.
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
