package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Corrections: a second answer to a question whose first answer the agent
// already has. The question stays answered, and the new answer goes to the
// session that got the first one. Nothing marks a correction in storage: it is
// an answer with an earlier one to the same question.

// correctable returns the answer to q that in corrects, or nil when in is a
// first answer. It is called with t locked, so no other answer can arrive
// meanwhile.
func correctable(ctx context.Context, r Repo, t *Thread, q *Question, in AnswerInput) (*Reply, error) {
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
	if prev.SessionID != t.SessionID {
		return nil, kernel.Conflict("another agent session continued this work, and it never got your first answer").
			WithFix("add a comment to the artifact instead: it goes to the session that has the work now")
	}
	return prev, nil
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
