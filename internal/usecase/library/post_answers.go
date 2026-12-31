package library

import (
	"cmp"
	"context"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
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
	var sends []sendKey
	still := newReader(s.store, a, s.clock.Now())
	for i := range qs {
		q := &qs[i]
		if q.SessionID != a.SessionID {
			continue
		}
		if err := s.stillGets(ctx, still, q.ThreadID, noQuestions(postID)); err != nil {
			return PostAnswers{}, q, err
		}
		item := PostAnswer{QuestionID: q.ID, Key: q.Detail.Key, N: q.Ordinal, Status: q.Status}
		send, err := s.answerFor(ctx, a, q, &item)
		if err != nil {
			return PostAnswers{}, q, err
		}
		sends = append(sends, send)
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
		return PostAnswers{}, nil, noQuestions(postID)
	}
	var files []string
	for _, it := range out.Items {
		if it.Answer != nil {
			files = append(files, media.SentBy(it.Answer.From, len(it.Answer.Files))...)
		}
	}
	comments, err := s.commentsStep(ctx, a, sends)
	if err != nil {
		return PostAnswers{}, nil, err
	}
	out.NextStep = media.WithFilesStep(comments, files)
	if waiting != nil {
		// Deleted: what is open stays open, and nobody can answer it.
		if _, err := s.store.GetThread(ctx, a.Owner, out.ThreadID); err != nil {
			return PostAnswers{}, waiting, err
		}
	}
	return out, nil, nil
}

func noQuestions(postID string) error {
	return kernel.NotFound("post %s has no question of this session", postID).
		WithFix("wait on the post id `cadenza post --ask` printed, from the session that posted it")
}

// answerFor puts q's answer into item as session a may read it: its own, or
// as history one another session picked up. send is what its own came in.
func (s *Service) answerFor(ctx context.Context, a Actor, q *Question, item *PostAnswer) (send sendKey, err error) {
	rep, mine, _, err := s.currentAnswer(ctx, a, q)
	if err != nil {
		return send, err
	}
	if !mine {
		if rep, err = s.answerAsHistory(ctx, rep); err != nil {
			return send, err
		}
	}
	if rep == nil {
		return send, nil
	}
	out, err := s.toResponse(ctx, a.Owner, rep, q, s.diffFiles(ctx, a.Owner))
	if err != nil {
		return send, err
	}
	if mine {
		send = rep.sendKey()
	}
	out.Correction = out.Correction && mine
	item.Answer, item.History, item.PickedUp = &out, !mine, mine && rep.DeliveredAt != nil
	return send, nil
}

// throughUndo runs read, which returns the question its error is about. A read
// takes several looks at the store, and the owner may answer, delete the
// artifact and undo that between them. So when the session's own question is
// refused, read runs again until two in a row find the artifact deleted, or
// not, at most three times.
//
// For one in a deleted artifact the error says so: "not found" alone reads as
// a wrong id, and that is what a session hears from which the artifact was
// hidden. It doesn't say to ask again: the same words would find the same
// question.
func (s *Service) throughUndo(ctx context.Context, a Actor, read func() (*Question, error)) error {
	before := false
	for try := 1; ; try++ {
		q, err := read()
		if q == nil || q.SessionID != a.SessionID || !kernel.Is(err, kernel.KindNotFound) && !kernel.Is(err, kernel.KindForbidden) {
			return err
		}
		deleted, derr := s.store.WasDeleted(ctx, a.Owner, q.ThreadID)
		if derr != nil {
			return err
		}
		if try < 3 && (try == 1 || deleted != before) {
			before = deleted
			continue
		}
		if !deleted {
			return err
		}
		if unseen, uerr := s.store.UnseenDeleted(ctx, a, q.ThreadID); unseen || uerr != nil {
			return cmp.Or(uerr, err)
		}
		return kernel.NotFound("the owner deleted the artifact question %s is in, so no answer will come", q.ID).
			WithReason(kernel.ReasonDeleted).
			WithFix("go on without the answer; if the owner brings the artifact back within %d days, you can wait for it again", DeleteGraceDays)
	}
}
