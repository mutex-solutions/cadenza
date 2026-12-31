package library

import (
	"context"
	"fmt"
	"slices"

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
	resp, err := s.toResponse(ctx, a.Owner, rep, q, s.diffFiles(ctx, a.Owner))
	if err != nil {
		return out, q, err
	}
	// Only a session that got the first answer has something to redo.
	resp.Correction = resp.Correction && mine
	var sends []sendKey
	if mine {
		sends = append(sends, rep.sendKey())
	}
	comments, err := s.commentsStep(ctx, a, sends)
	if err != nil {
		return out, q, err
	}
	out.Answer, out.NextStep = &resp, media.WithFilesStep(comments, media.SentBy(resp.From, len(resp.Files)))
	return out, q, nil
}

// commentsStep tells an agent that waits of the comments that came in the same
// sends as its answers and that it has not read, "" for none. They stay in its
// inbox. The apps call a note on the whole of a version a comment, too.
func (s *Service) commentsStep(ctx context.Context, a Actor, sends []sendKey) (string, error) {
	sends = slices.DeleteFunc(sends, func(k sendKey) bool { return k.id == "" })
	if len(sends) == 0 {
		return "", nil
	}
	cursor, err := s.store.GetCursor(ctx, a.SessionID)
	if err != nil {
		return "", err
	}
	unread, err := s.store.Undelivered(ctx, a.Owner, a.SessionID, cursor, inboxPage+maxSend)
	if err != nil {
		return "", err
	}
	n := 0
	for i := range unread {
		if k := unread[i].Kind; (k == librarydomain.ReplyComment || k == librarydomain.ReplyNote) && slices.Contains(sends, unread[i].sendKey()) {
			n++
		}
	}
	switch n {
	case 0:
		return "", nil
	case 1:
		return "There is 1 comment: run `cadenza inbox`.", nil
	}
	return fmt.Sprintf("There are %d comments: run `cadenza inbox`.", n), nil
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
