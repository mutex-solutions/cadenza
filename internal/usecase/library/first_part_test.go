package library_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// An inbox with more than one read gives says that it is the first part, and
// the next read gives the rest and doesn't say it.
func TestAnInboxThatStopsAtItsLimitSaysSo(t *testing.T) {
	const page, more = 200, 3
	f := setup(t)
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", NewThread: true, RetryID: "r", Attachments: note("Plan")})
	mustOK(t, err)
	for i := range page + more {
		_, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: out.PostID, Kind: librarydomain.ReplyNote, Text: fmt.Sprint(i)})
		mustOK(t, err)
	}
	for _, want := range []struct {
		items int
		more  bool
	}{{page, true}, {more, false}} {
		got, err := f.Library.Responses(ctx, f.a)
		mustOK(t, err)
		if len(got.Items) != want.items || strings.Contains(got.NextStep, "only the first part: run `cadenza inbox` again") != want.more {
			t.Errorf("%d items, want %d; more waits: %v; says %q", len(got.Items), want.items, want.more, got.NextStep)
		}
		mustOK(t, f.Library.Ack(ctx, f.a, got.Cursor))
	}
}
