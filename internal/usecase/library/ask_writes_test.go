package library_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Count both writes even when a different timestamp hides the repeat from the SQL trace.
type askWrites struct {
	library.Store
	updates int
}

type askRepo struct {
	library.Repo
	writes *askWrites
}

func (s *askWrites) InTx(c context.Context, fn func(library.Repo) error) error {
	return s.Store.InTx(c, func(r library.Repo) error { return fn(askRepo{r, s}) })
}

func (r askRepo) UpdateThread(c context.Context, thread *library.Thread) error {
	r.writes.updates++
	return r.Repo.UpdateThread(c, thread)
}

func TestDecisionAndQuestionUpdateTheThreadOnce(t *testing.T) {
	f := setup(t)
	post, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Round", RetryID: "start", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	mustOK(t, err)
	for _, in := range []library.AskInput{
		{ThreadID: post.ThreadID, Text: "Ready?", Why: "next step", IfYes: "continue", IfNo: "stop", RetryID: "decision", RequireContext: true},
		{PostID: post.PostID, Text: "Ready?", RetryID: "follow-up"},
	} {
		store := &askWrites{Store: f.Store.Library()}
		_, err := serviceWithStore(f, store).Ask(ctx, f.a, in)
		mustOK(t, err)
		if store.updates != 1 {
			t.Errorf("%s made %d thread updates, want 1", in.RetryID, store.updates)
		}
	}
}
