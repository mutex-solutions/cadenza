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
func (s *Service) PostAnswers(ctx context.Context, a Actor, postID string) (out PostAnswers, err error) {
	err = s.throughUndo(ctx, a, func() (q *Question, err error) {
		out, q, err = s.postAnswers(ctx, a, postID)
		return q, err
	})
	if err != nil {
		return PostAnswers{}, err
	}
	return out, nil
}

// postAnswers is one read of the state; with an error that is about one of
// the session's questions, it returns that question.
func (s *Service) postAnswers(ctx context.Context, a Actor, postID string) (PostAnswers, *Question, error) {
	qs, err := s.store.ListPostQuestions(ctx, a.Owner, postID)
	if err != nil {
		return PostAnswers{}, nil, err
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
			return PostAnswers{}, q, cmp.Or(err, lostEditing(q.ThreadID))
		}
		item := PostAnswer{QuestionID: q.ID, Key: q.Detail.Key, N: q.Ordinal, Status: q.Status}
		if item.Answer, item.History, err = s.answerFor(ctx, a, q); err != nil {
			return PostAnswers{}, q, err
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
		return PostAnswers{}, nil, kernel.NotFound("post %s has no question of this session", postID).
			WithFix("wait on the post id `cadenza post --ask` printed, from the session that posted it")
	}
	if waiting != nil {
		// Deleted: what is open stays open, and nobody can answer it.
		if _, err := s.store.GetThread(ctx, a.Owner, out.ThreadID); err != nil {
			return PostAnswers{}, waiting, err
		}
	}
	return out, nil, nil
}

// answerFor is q's answer as session a may read it: its own, or as history
// one another session picked up.
func (s *Service) answerFor(ctx context.Context, a Actor, q *Question) (resp *Response, history bool, err error) {
	rep, mine, _, err := s.currentAnswer(ctx, a, q)
	if err != nil {
		return nil, false, err
	}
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

// throughUndo runs read, which returns the question its error is about. A read
// takes several looks at the store, and the owner may delete the artifact and
// undo it between them: when the session's own question is refused although
// its artifact isn't deleted, read runs once more.
//
// For one in a deleted artifact the error says so: "not found" alone reads as
// a wrong id. It doesn't say to ask again: the same words would find the same
// question.
func (s *Service) throughUndo(ctx context.Context, a Actor, read func() (*Question, error)) error {
	for again := false; ; again = true {
		q, err := read()
		missing := kernel.Is(err, kernel.KindNotFound)
		// Forbidden: the permission to edit goes and comes back with the artifact.
		if q == nil || q.SessionID != a.SessionID || !missing && !kernel.Is(err, kernel.KindForbidden) {
			return err
		}
		if missing {
			if deleted, derr := s.store.WasDeleted(ctx, a.Owner, q.ThreadID); derr != nil {
				return err
			} else if deleted {
				return kernel.NotFound("the owner deleted the artifact question %s is in, so no answer will come", q.ID).
					WithFix("go on without the answer; if the owner brings the artifact back within %d days, you can wait for it again", DeleteGraceDays)
			}
		}
		if again {
			return err
		}
	}
}
