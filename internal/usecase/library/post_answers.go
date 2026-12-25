package library

import (
	"cmp"
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// PostAnswers is the state of every question the session asked on one
// version, with the answers it has. It does not block; the HTTP layer waits
// for events and calls it again. Handing over an answer does not pick it up:
// the agent acknowledges what it read.
func (s *Service) PostAnswers(ctx context.Context, a Actor, postID string) (PostAnswers, error) {
	qs, err := s.store.ListPostQuestions(ctx, a.Owner, postID)
	if err != nil {
		return PostAnswers{}, err
	}
	out := PostAnswers{PostID: postID, Status: AnswersClosed, Items: []PostAnswer{}}
	var waiting *Question
	still := newReader(s.store, a, s.clock.Now())
	for i := range qs {
		q := &qs[i]
		if q.SessionID != a.SessionID {
			continue
		}
		if ok, err := still.gets(ctx, q.ThreadID); err != nil || !ok {
			return PostAnswers{}, cmp.Or(err, lostEditing(q.ThreadID))
		}
		item := PostAnswer{QuestionID: q.ID, Key: q.Detail.Key, N: q.Ordinal, Status: q.Status}
		if item.Answer, item.History, err = s.answerFor(ctx, a, q); err != nil {
			return PostAnswers{}, err
		}
		if q.Status == librarydomain.QuestionAnswered && item.Answer == nil {
			// Taken back between the two reads: the question is open again.
			item.Status = librarydomain.QuestionOpen
		}
		if item.Status == librarydomain.QuestionOpen {
			out.Open++
			out.Status = AnswersOpen
			waiting = q
		}
		out.ThreadID = q.ThreadID
		out.Items = append(out.Items, item)
	}
	if len(out.Items) == 0 {
		return PostAnswers{}, kernel.NotFound("post %s has no question of this session", postID).
			WithFix("wait on the post id `cadenza post --ask` printed, from the session that posted it")
	}
	if waiting != nil {
		// Deleted: what is open stays open, and nobody can answer it.
		if _, err := s.store.GetThread(ctx, a.Owner, out.ThreadID); err != nil {
			return PostAnswers{}, s.askedInDeleted(ctx, a, waiting, err)
		}
	}
	return out, nil
}

// answerFor is q's answer as session a may read it: its own, or as history
// one another session picked up.
func (s *Service) answerFor(ctx context.Context, a Actor, q *Question) (resp *Response, history bool, err error) {
	rep, err := s.currentAnswer(ctx, q)
	if err != nil {
		return nil, false, err
	}
	mine := rep != nil && rep.SessionID == a.SessionID
	if !mine {
		if rep, err = s.answerAsHistory(ctx, rep); err != nil {
			return nil, false, err
		}
	}
	if rep == nil {
		return nil, false, nil
	}
	out, err := s.toResponse(ctx, a.Owner, rep, q)
	if err != nil {
		return nil, false, err
	}
	out.Correction = out.Correction && mine
	return &out, !mine, nil
}

// askedInDeleted is err, or for the session's own question in an artifact the
// owner deleted what happened to it: "not found" alone reads as a wrong id.
// It doesn't say to ask again: the same words would find the same question.
func (s *Service) askedInDeleted(ctx context.Context, a Actor, q *Question, err error) error {
	if q == nil || q.SessionID != a.SessionID || !kernel.Is(err, kernel.KindNotFound) {
		return err
	}
	deleted, derr := s.store.WasDeleted(ctx, a.Owner, q.ThreadID)
	if derr != nil || !deleted {
		return err
	}
	return kernel.NotFound("the owner deleted the artifact question %s is in, so no answer will come", q.ID).
		WithFix("go on without the answer; if the owner brings the artifact back within %d days, you can wait for it again", DeleteGraceDays)
}
