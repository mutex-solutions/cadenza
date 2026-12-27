package library_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

type saveReads struct {
	library.Repo
	plain, locked         int
	questions, questionNo int
}

func (r *saveReads) GetDraft(ctx context.Context, owner kernel.OwnerID, id string) (*library.Draft, error) {
	r.plain++
	return r.Repo.GetDraft(ctx, owner, id)
}

func (r *saveReads) GetDraftForUpdate(ctx context.Context, owner kernel.OwnerID, id string) (*library.Draft, error) {
	r.locked++
	return r.Repo.GetDraftForUpdate(ctx, owner, id)
}

type countSaveStore struct {
	library.Store
	reads *saveReads
}

func (s countSaveStore) GetDraft(ctx context.Context, owner kernel.OwnerID, id string) (*library.Draft, error) {
	s.reads.plain++
	return s.Store.GetDraft(ctx, owner, id)
}

func (s countSaveStore) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return s.Store.InTx(ctx, func(r library.Repo) error {
		s.reads.Repo = r
		return fn(s.reads)
	})
}

func (f *fixture) countSaveReads() (*library.Service, *saveReads) {
	reads := &saveReads{}
	lib := library.NewService(library.Deps{Store: countSaveStore{f.Store.Library(), reads}, Files: f.Files,
		Templates: f.Catalog, Renderer: testkit.Markdown{}, Clock: f.Clock, Publisher: f.Bus,
		Permissions: f.Permission, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL})
	return lib, reads
}

func TestLiveSaveReadsDraftOnceBeforeLocking(t *testing.T) {
	f := setup(t)
	d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Title: "Plan", Body: "first", Live: true})
	mustOK(t, err)
	lib, reads := f.countSaveReads()
	_, err = lib.SaveDraft(ctx, f.owner, library.DraftInput{ID: d.ID, Title: "Plan", Body: "next", Live: true, Revision: &d.Revision})
	mustOK(t, err)
	reads.checkDraftReads(t)

	lib, reads = f.countSaveReads()
	_, err = lib.SaveDraft(ctx, f.owner, library.DraftInput{ID: d.ID, Body: "late", Live: true, Revision: &d.Revision})
	if !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("late save: got %v, want conflict", err)
	}
	reads.checkDraftReads(t)
}

func (reads *saveReads) checkDraftReads(t *testing.T) {
	t.Helper()
	if reads.plain != 1 || reads.locked != 1 {
		t.Errorf("draft reads: %d before lock, %d locked; want one of each", reads.plain, reads.locked)
	}
}

func (r *saveReads) GetQuestion(ctx context.Context, owner kernel.OwnerID, id string) (*library.Question, error) {
	r.questions++
	return r.Repo.GetQuestion(ctx, owner, id)
}

func (r *saveReads) AddTrace(ctx context.Context, line library.TraceLine) error {
	r.questionNo = line.QuestionNo
	return r.Repo.AddTrace(ctx, line)
}

func TestAnswerTracesTheQuestionAlreadyRead(t *testing.T) {
	f := setup(t)
	post := f.postAsking(t, "ask", manyQuestions(3))
	lib, reads := f.countSaveReads()
	_, err := lib.Answer(ctx, f.owner, post.QuestionIDs[2], library.AnswerInput{Text: "yes"})
	mustOK(t, err)
	if reads.questions != 1 || reads.questionNo != 3 {
		t.Errorf("answer read the question %d times and traced number %d; want one read and number 3", reads.questions, reads.questionNo)
	}
}
