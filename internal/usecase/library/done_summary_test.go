package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The done summary belongs to a finished thread; new activity clears it so
// a reopened thread does not still say the earlier work is finished.
func TestDoneSummaryClearedByNewActivity(t *testing.T) {
	f := setup(t)
	show, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout", RetryID: "r1",
		Attachments: []library.AttachmentInput{f.progress(t)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.Done(ctx, f.a, show.ThreadID, "shipped"); err != nil {
		t.Fatal(err)
	}
	if v, _ := f.Library.ThreadView(ctx, f.owner, show.ThreadID); v.Thread.Status != librarydomain.ThreadReady || v.Thread.Summary != "shipped" {
		t.Fatalf("done: %+v", v.Thread)
	}
	if _, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Round 2", ThreadID: show.ThreadID, RetryID: "r2",
		Attachments: []library.AttachmentInput{f.progress(t)}}); err != nil {
		t.Fatal(err)
	}
	if v, _ := f.Library.ThreadView(ctx, f.owner, show.ThreadID); v.Thread.Status != librarydomain.ThreadActive || v.Thread.Summary != "" {
		t.Fatalf("after a new post: %+v", v.Thread)
	}
	if _, err := f.Library.Done(ctx, f.a, show.ThreadID, "all fixed"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: show.ThreadID, Text: "Also this?", RetryID: "q1"}); err != nil {
		t.Fatal(err)
	}
	if v, _ := f.Library.ThreadView(ctx, f.owner, show.ThreadID); v.Thread.Summary != "" {
		t.Fatalf("after a question: %+v", v.Thread)
	}
}
