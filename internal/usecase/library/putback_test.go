package library_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// publishOn publishes title and body as the canvas's next version.
func (f *fixture) publishOn(t *testing.T, canvas, title, body string) {
	t.Helper()
	d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ArtifactID: canvas, Title: title, Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID}); err != nil {
		t.Fatal(err)
	}
}

// A canvas gets its earlier text and title back, and stays taken back when
// the owner had unpublished it.
func TestPutBackACanvas(t *testing.T) {
	f := setup(t)
	id := f.canvas(t, "Plan", "first").ArtifactID
	f.publishOn(t, id, "Another title", "second")
	if err := f.Library.SetPublished(ctx, f.owner, id, false); err != nil {
		t.Fatal(err)
	}
	sub := f.Bus.Subscribe(10)
	defer sub.Close()
	out, err := f.Library.PutBack(ctx, f.owner, id, library.PutBackInput{Version: 1, BaseVersion: 2})
	if err != nil || out.Version != 3 || out.ArtifactID != id {
		t.Fatalf("%+v %v", out, err)
	}
	if e := <-sub.C; e.Kind != eventlogdomain.EventArtifactPublished || e.RefID != out.PostID {
		t.Fatalf("event %+v", e)
	}
	v := f.thread(t, id)
	if v.Thread.Title != "Plan" || !v.Thread.Unpublished || v.Thread.Unread {
		t.Fatalf("the canvas is %+v", v.Thread)
	}
	if p := v.Posts[2]; p.ID != out.PostID || p.Summary != "first" || p.Title != "Plan" || p.RestoredFrom != 1 {
		t.Fatalf("version 3 is %+v", p)
	}
}

// A copy says nothing about how the version was made.
func TestPutBackIsNotTraceableInACopy(t *testing.T) {
	f := setup(t)
	id := f.canvas(t, "Plan", "first").ArtifactID
	f.publishOn(t, id, "Plan", "second")
	if _, err := f.Library.PutBack(ctx, f.owner, id, library.PutBackInput{Version: 1, BaseVersion: 2}); err != nil {
		t.Fatal(err)
	}
	if snap, err := f.Library.Snapshot(ctx, f.owner, id, 0); err != nil || snap.Version != 3 || snap.Post.RestoredFrom != 0 {
		t.Fatalf("snapshot %+v %v", snap, err)
	}
}

// An agent's version comes back with its template and files, asks nothing
// again, and does not answer the changes the owner asked for.
func TestPutBackAnAgentsVersion(t *testing.T) {
	f := setup(t)
	first, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout", Lang: "vi", RetryID: "r1", Review: true,
		Attachments: []library.AttachmentInput{f.uiChange(t)}})
	if err != nil {
		t.Fatal(err)
	}
	id := first.ThreadID
	second, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Worse", Lang: "en-GB", ThreadID: id, RetryID: "r2", Review: true,
		Attachments: []library.AttachmentInput{f.progress(t)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.Answer(ctx, f.owner, second.QuestionID, library.AnswerInput{Verdict: librarydomain.VerdictRequestChanges,
		Text: "go back", PostID: second.PostID}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.PutBack(ctx, f.owner, id, library.PutBackInput{Version: 1, BaseVersion: 2}); err != nil {
		t.Fatal(err)
	}
	v := f.thread(t, id)
	got, was := v.Posts[2], v.Posts[0]
	if got.Lang != "vi" {
		t.Errorf("restored language = %q, want vi", got.Lang)
	}
	a, _ := json.Marshal(got.Attachments)
	b, _ := json.Marshal(was.Attachments)
	if string(a) != string(b) || got.Title != was.Title || got.RestoredFrom != 1 {
		t.Fatalf("version 3 is %+v, want what version 1 holds", got)
	}
	if len(v.Questions) != 2 || v.Thread.Status != librarydomain.ThreadChangesRequested || v.Thread.Title != "Checkout" {
		t.Fatalf("%d questions, thread %+v", len(v.Questions), v.Thread)
	}
	// A version's own title never renames an agent's artifact.
	if _, err := f.Library.PutBack(ctx, f.owner, id, library.PutBackInput{Version: 2, BaseVersion: 3}); err != nil {
		t.Fatal(err)
	}
	if v := f.thread(t, id); v.Posts[3].Title != "Worse" || v.Thread.Title != "Checkout" {
		t.Fatalf("version 4 is %q in %q, want Worse in Checkout", v.Posts[3].Title, v.Thread.Title)
	}
}

// The owner made the version, so it is no news to them.
func TestPutBackCountsAsRead(t *testing.T) {
	made := time.UnixMilli(1000)
	thread := library.Thread{Status: librarydomain.ThreadActive, NextSeq: 3, UpdatedAt: made, ReadAt: made}
	if _, err := thread.PutBack("Plan", made.Add(time.Hour)); err != nil || thread.Unread() {
		t.Fatalf("unread %v, %v", thread.Unread(), err)
	}
}

func TestPutBackRefuses(t *testing.T) {
	f := setup(t)
	id := f.canvas(t, "Plan", "first").ArtifactID
	f.publishOn(t, id, "Plan", "second")
	asked, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Which one?", RetryID: "r1", Attachments: []library.AttachmentInput{{
		Template: "decision", Data: json.RawMessage(`{"what":"Which one?","why":"Both work."}`)}}})
	if err != nil {
		t.Fatal(err)
	}
	f.postTo(t, asked.ThreadID, "Work")
	for name, c := range map[string]struct {
		id   string
		in   library.PutBackInput
		want kernel.Kind
	}{
		"a newer version unseen": {id, library.PutBackInput{Version: 1, BaseVersion: 1}, kernel.KindConflict},
		"the latest itself":      {id, library.PutBackInput{Version: 2, BaseVersion: 2}, kernel.KindInvalid},
		"no such version":        {id, library.PutBackInput{Version: 9, BaseVersion: 2}, kernel.KindInvalid},
		"no base version":        {id, library.PutBackInput{Version: 1}, kernel.KindInvalid},
		"a question":             {asked.ThreadID, library.PutBackInput{Version: 1, BaseVersion: 2}, kernel.KindInvalid},
		"an unknown artifact":    {"t_missing", library.PutBackInput{Version: 1, BaseVersion: 2}, kernel.KindNotFound},
	} {
		if _, err := f.Library.PutBack(ctx, f.owner, c.id, c.in); !kernel.Is(err, c.want) {
			t.Errorf("%s: %v, want %s", name, err, c.want)
		}
	}
	if _, err := f.Library.PutBack(ctx, "o_other", id, library.PutBackInput{Version: 1, BaseVersion: 2}); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("another account: %v, want not found", err)
	}
	if err := f.Library.SetThreadStatus(ctx, f.owner, id, library.ThreadStatusInput{Status: librarydomain.ThreadArchived}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.PutBack(ctx, f.owner, id, library.PutBackInput{Version: 1, BaseVersion: 2}); !kernel.Is(err, kernel.KindConflict) {
		t.Errorf("archived: %v, want conflict", err)
	}
	if n := len(f.thread(t, id).Posts); n != 2 {
		t.Errorf("%d versions after the refusals, want 2", n)
	}
}

func TestPutBackAnUntaggedVersion(t *testing.T) {
	f := setup(t)
	id := f.post(t, "First")
	for _, in := range []library.ShowInput{
		{Title: "Second", Lang: "vi", RetryID: "r2", Attachments: []library.AttachmentInput{f.progress(t)}},
		{Title: "Which one?", Lang: "fr", RetryID: "r3", Attachments: []library.AttachmentInput{{
			Template: "decision", Data: json.RawMessage(`{"what":"Which one?","why":"Both work."}`)}}},
	} {
		in.ThreadID = id
		if _, err := f.Library.Show(ctx, f.a, in); err != nil {
			t.Fatal(err)
		}
	}
	f.postTo(t, id, "After the question")
	if got := f.thread(t, id).Posts[3].Lang; got != "vi" {
		t.Errorf("after a question: language = %q, want vi", got)
	}
	if _, err := f.Library.PutBack(ctx, f.owner, id, library.PutBackInput{Version: 1, BaseVersion: 4}); err != nil {
		t.Fatal(err)
	}
	if got := f.thread(t, id).Posts[4].Lang; got != "" {
		t.Errorf("restored untagged version got %q", got)
	}
}
