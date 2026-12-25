package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The first policy read correctly refuses the former editor. A delete before
// the next read must not turn that refusal into delivery of an unread answer.
func TestDeleteDuringWaitDoesNotGiveAnswersBackToARemovedEditor(t *testing.T) {
	for name := range waits {
		t.Run(name, func(t *testing.T) {
			f := setupTogether(t)
			f.allowEdit(t, f.ed)
			post := askOnPost(t, f.fixture, f.ed, library.ShowInput{Title: "Plan", ThreadID: f.art, RetryID: "r2", BaseVersion: 1})
			_, err := f.Library.Answer(ctx, f.owner, post.QuestionIDs[0], library.AnswerInput{Text: "yes"})
			mustOK(t, err)
			grants, err := f.Permission.Grants(ctx, f.owner)
			mustOK(t, err)
			for _, g := range grants.Grants {
				if g.CanEdit {
					mustOK(t, f.Permission.RemoveGrant(ctx, f.owner, g.ID))
				}
			}
			if _, err := waits[name](f.Library, f.ed, post); err == nil {
				t.Fatal("the editor still has access before deletion")
			}
			store := &undoneStore{Store: f.Store.Library(), afterPolicy: func() {
				mustOK(t, f.Library.Delete(ctx, f.owner, f.art))
			}}
			s := serviceWithStore(f.fixture, store)
			if name == "a post" {
				out, err := s.PostAnswers(ctx, f.ed, post.PostID)
				for _, item := range out.Items {
					if item.Answer != nil {
						t.Fatal("removed editor received post answer")
					}
				}
				if err == nil {
					t.Fatal("expected post wait to be refused")
				}
			} else {
				out, _, err := s.QuestionState(ctx, f.ed, post.QuestionIDs[0])
				if out.Answer != nil {
					t.Fatal("removed editor received question answer")
				}
				if err == nil {
					t.Fatal("expected question wait to be refused")
				}
			}
			if store.afterPolicy != nil {
				t.Fatal("the wait never checked permission")
			}
		})
	}
}

// An answer committed before deletion is still available. The wait must not
// tell the agent to go on without it just because the first read saw it open.
func TestWaitSeesAnAnswerSentJustBeforeDelete(t *testing.T) {
	for name, wait := range waits {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			post := askOnPost(t, f, f.a, library.ShowInput{Title: "Plan", RetryID: "r1"})
			store := &undoneStore{Store: f.Store.Library(), beforeThread: func() {
				_, err := f.Library.Answer(ctx, f.owner, post.QuestionIDs[0], library.AnswerInput{Text: "yes"})
				mustOK(t, err)
				mustOK(t, f.Library.Delete(ctx, f.owner, post.ThreadID))
			}}
			got, err := wait(serviceWithStore(f, store), f.a, post)
			fresh, freshErr := wait(f.Library, f.a, post)
			mustOK(t, freshErr)
			if err != nil || got != fresh {
				t.Fatalf("first wait: %q, %v; fresh wait: %q", got, err, fresh)
			}
		})
	}
}
