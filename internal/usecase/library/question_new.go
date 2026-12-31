package library

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/textform"
)

// questionSpec is what a new question says.
type questionSpec struct {
	postID, text    string
	choices         []string
	waiting, review bool
	byGrant         bool
	notify, retryID string
	at              time.Time
	// textHTML is the HTML to store when it is more than the rendered text.
	textHTML string
	ordinal  int
	detail   QuestionDetail
	// quiet records no event: another question of the same post speaks for it.
	quiet bool
}

func (s *Service) newQuestion(ctx context.Context, r Repo, rec *recorder, a Actor, t *Thread, in questionSpec) (*Question, error) {
	if in.textHTML == "" {
		in.textHTML = renderAsked(s.render, in.text)
	}
	q := &Question{ID: kernel.NewID("q"), Owner: a.Owner, ThreadID: t.ID, PostID: in.postID, SessionID: a.SessionID,
		Text: in.text, TextHTML: in.textHTML, Choices: in.choices, Waiting: in.waiting, NotifyTitle: kernel.ClipTitle(textform.Title(in.notify), MaxTitle),
		Status: librarydomain.QuestionOpen, RetryID: in.retryID, Review: in.review, ByGrant: in.byGrant, Ordinal: in.ordinal, Detail: in.detail,
		CreatedAt: in.at}
	if err := r.CreateQuestion(ctx, q); err != nil {
		return nil, err
	}
	asked := t.did(byAgent(a), librarydomain.TraceAsked, in.at).About(librarydomain.SubjectQuestion, q.ID)
	asked.QuestionNo = q.Ordinal
	if err := rec.trace(ctx, asked); err != nil {
		return nil, err
	}
	if in.quiet {
		return q, nil
	}
	if _, err := rec.add(ctx, s.event(a, eventlogdomain.EventQuestionAsked, t.ID, q.ID, in.at)); err != nil {
		return nil, err
	}
	return q, nil
}
