// An inbox page reads the questions and correction marks together.

package library_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

type inboxStore struct {
	library.Store
	lookups int
	pages   int
}

func (s *inboxStore) InboxQuestions(ctx context.Context, owner kernel.OwnerID, ids []string) (map[string]library.InboxQuestion, error) {
	s.pages++
	return s.Store.InboxQuestions(ctx, owner, ids)
}

func (s *inboxStore) AnswerBefore(ctx context.Context, rep *library.Reply) (*library.Reply, error) {
	s.lookups++
	return s.Store.AnswerBefore(ctx, rep)
}

func (s *inboxStore) GetQuestion(ctx context.Context, owner kernel.OwnerID, id string) (*library.Question, error) {
	s.lookups++
	return s.Store.GetQuestion(ctx, owner, id)
}

func TestInboxWithoutPerAnswerReads(t *testing.T) {
	f := setup(t)
	ask, _ := askAnswered(t, f, true)
	_, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Again: true, Choice: "no"})
	mustOK(t, err)
	other, err := f.Library.Ask(ctx, f.a, library.AskInput{Title: "Other", Text: "Redis?", RetryID: "q2"})
	mustOK(t, err)
	_, err = f.Library.Answer(ctx, f.owner, other.QuestionID, library.AnswerInput{Text: "yes"})
	mustOK(t, err)
	store := &inboxStore{Store: f.Store.Library()}
	s := library.NewService(library.Deps{Store: store, Publisher: f.Bus, Clock: f.Clock})
	got, err := s.Responses(ctx, f.a)
	mustOK(t, err)
	if len(got.Items) != 2 || !got.Items[0].Correction || got.Items[0].Question != "Postgres?" ||
		got.Items[1].Correction || got.Items[1].Question != "Redis?" {
		t.Fatalf("mixed inbox: %+v", got)
	}
	if store.lookups != 0 || store.pages != 1 {
		t.Fatalf("%d individual question or correction lookups, %d page reads", store.lookups, store.pages)
	}
}
