package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// QuestionState is what `cadenza wait` reports. It does not block; the HTTP
// layer waits for events and calls it again. Handing over an answer does not
// pick it up: the agent acknowledges it (responses-ack) once its files are
// saved, and an answer the owner took back meanwhile is then "not found".
func (s *Service) QuestionState(ctx context.Context, a Actor, questionID string) (out WaitOutput, q *Question, err error) {
	err = s.throughUndo(ctx, a, func() (*Question, error) {
		out, q, err = s.questionState(ctx, a, questionID)
		return q, err
	})
	if err != nil {
		return WaitOutput{}, nil, err
	}
	return out, q, nil
}

// questionState is one read of the state. With an error it still returns the
// question, if there is one.
func (s *Service) questionState(ctx context.Context, a Actor, questionID string) (WaitOutput, *Question, error) {
	q, err := s.store.GetQuestion(ctx, a.Owner, questionID)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		return WaitOutput{}, nil, err
	}
	rep, mine, err := s.waitAnswer(ctx, a, q, questionID, err)
	if err != nil {
		return WaitOutput{}, q, err
	}
	out := WaitOutput{QuestionID: q.ID, Status: q.Status, ReplacedBy: q.ReplacedBy}
	if q.Status != librarydomain.QuestionAnswered {
		return out, q, nil
	}
	if rep == nil {
		// Taken back between the two reads: the question is open again.
		out.Status = librarydomain.QuestionOpen
		return out, q, nil
	}
	resp, err := s.toResponse(ctx, a.Owner, rep, q)
	if err != nil {
		return out, q, err
	}
	// Only a session that got the first answer has something to redo.
	resp.Correction = resp.Correction && mine
	out.Answer, out.NextStep = &resp, media.FilesStepFrom(media.SentBy(resp.From, len(resp.Files)))
	return out, q, nil
}

// waitAnswer is the answer the caller may see: its own to read as in its inbox
// (mine), or the one in the artifact's history. loadErr is what reading the
// question said.
func (s *Service) waitAnswer(ctx context.Context, a Actor, q *Question, questionID string, loadErr error) (*Reply, bool, error) {
	rep, mine, made, err := s.currentAnswer(ctx, a, q)
	if err != nil {
		return nil, false, err
	}
	// The maker gets its answers while it lives: nothing else to read for it.
	if mine && made {
		return rep, true, nil
	}
	if mine {
		if mine, err = newReader(s.store, a, s.clock.Now()).asked(ctx, rep.ThreadID); err != nil {
			return nil, false, err
		}
		if !mine {
			return nil, false, s.lostEditing(ctx, a, rep.ThreadID, kernel.NotFound("question %s not found", questionID))
		}
		return rep, true, nil
	}
	n := named{what: "question", id: questionID, threadID: q.threadOf(), loadErr: loadErr, holderOnly: true,
		asker: q != nil && q.SessionID == a.SessionID}
	if err := s.checked(ctx, a, func(g *gate) error {
		return s.inThread(ctx, s.store, a, g, n)
	}); err != nil {
		return nil, false, err
	}
	rep, err = s.answerAsHistory(ctx, rep)
	return rep, false, err
}
