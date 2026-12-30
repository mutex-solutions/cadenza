package library_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Before posts recorded whether they only asked a question, the attachment
// and its generated question were saved as usual. The new column defaults to false.
type oldPostStore struct{ library.Store }
type oldPostRepo struct{ library.Repo }

func (s oldPostStore) InTx(ctx context.Context, fn func(library.Repo) error) error {
	return s.Store.InTx(ctx, func(r library.Repo) error { return fn(oldPostRepo{r}) })
}

func (r oldPostRepo) CreatePost(ctx context.Context, p *library.Post) error {
	old := *p
	old.Question = false
	return r.Repo.CreatePost(ctx, &old)
}

func TestReviewSkipsOldAndNewQuestionPosts(t *testing.T) {
	f := setup(t)
	store := f.Store.Library()
	options := library.AttachmentInput{Template: "options", Data: json.RawMessage(`{"question":"Which layout?","options":[{"title":"Single column","text":"simpler"},{"title":"Two columns","text":"denser"}]}`)}
	in := library.ShowInput{Title: "Layout", RetryID: "old", Attachments: []library.AttachmentInput{options}}
	old, err := f.libraryOn(oldPostStore{store}).Show(ctx, f.a, in)
	mustOK(t, err)
	in.ThreadID, in.RetryID = old.ThreadID, "new"
	current, err := f.Library.Show(ctx, f.a, in)
	mustOK(t, err)
	for id, want := range map[string]bool{old.PostID: false, current.PostID: true} {
		p, err := store.GetPost(ctx, f.owner, id)
		mustOK(t, err)
		if p.Question != want {
			t.Fatalf("post %s: question marker %v, want %v", id, p.Question, want)
		}
	}

	work, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Layout", ThreadID: old.ThreadID, RetryID: "work", Review: true,
		Attachments: []library.AttachmentInput{f.progress(t)}})
	mustOK(t, err)
	posts := f.thread(t, old.ThreadID).Posts
	if len(posts) != 3 || !posts[0].QuestionOnly || !posts[1].QuestionOnly || posts[2].QuestionOnly || posts[2].ID != work.PostID {
		t.Fatal("expected two questions followed by the first work tab")
	}
	if q := questionView(t, f, old.ThreadID, work.QuestionID); !strings.Contains(q.TextHTML, "“Layout” (version 1)?") {
		t.Fatalf("the card says %s, the tab Version 1", q.TextHTML)
	}
}
