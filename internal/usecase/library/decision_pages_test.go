package library_test

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Two questions with the same words, both skipped: an editor still tells
// which decision belongs to which.
func TestDecisionsOnTheSameWordsKeepTheirKeys(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", ThreadID: f.art, RetryID: "two", BaseVersion: 1, Attachments: note("two"),
		Questions: []library.PostQuestion{{Text: "Ship?", Key: "a"}, {Text: "Ship?", Key: "b"}}})
	mustOK(t, err)
	for _, id := range out.QuestionIDs {
		_, err = f.Library.Answer(ctx, f.owner, id, library.AnswerInput{Skip: true})
		mustOK(t, err)
	}
	f.pickUp(t, f.a)
	for i, d := range f.decisions(t, 2) {
		eq(t, "the decision", []any{d.Question, d.QuestionID, d.Key, d.Skipped}, []any{"Ship?", out.QuestionIDs[i], []string{"a", "b"}[i], true})
	}
}

// Past 200 decisions the earliest are on a page of their own, reached with
// what the page before gave; none is lost or given twice.
func TestEarlierDecisionsAreAPageAway(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	post := f.firstPost(t)
	for i := range 201 {
		_, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: post, Kind: librarydomain.ReplyNote, Text: fmt.Sprint(i)})
		mustOK(t, err)
	}
	picked := 0
	for picked < 201 {
		n := len(f.pickUp(t, f.a))
		if n == 0 {
			t.Fatalf("the inbox gave %d of 201", picked)
		}
		picked += n
	}
	read := func(before string) library.ArtifactContent {
		t.Helper()
		c, err := f.Library.ReadArtifact(ctx, f.ed, f.art, before)
		mustOK(t, err)
		return c
	}
	latest := read("")
	eq(t, "the latest page", []any{len(latest.Decisions), latest.Decisions[0].Text, latest.Decisions[199].Text, latest.DecisionsBefore},
		[]any{200, "1", "200", latest.Decisions[0].ID})
	first := read(latest.DecisionsBefore)
	eq(t, "the page before", []any{len(first.Decisions), first.Decisions[0].Text, first.DecisionsBefore}, []any{1, "0", ""})
	eq(t, "before the first", len(read(first.Decisions[0].ID).Decisions), 0)
	_, err := f.Library.ReadArtifact(ctx, f.ed, f.art, "r_unknown")
	wantKind(t, "a page after nothing", err, kernel.KindInvalid, "no decision on this artifact")
}
