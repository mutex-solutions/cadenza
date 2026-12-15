package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Replies are numbered by their events, and an agent acknowledges up to the
// highest number it was given. While a lower number may still commit,
// Responses must not hand out the higher one: acknowledging it would mark the
// lower reply delivered unseen (issue #27).
func TestResponsesWaitForEarlierNumbersToSettle(t *testing.T) {
	f := setup(t)
	ask, err := f.Library.Ask(ctx, f.a, library.AskInput{Title: "T", Text: "Ship it?", RetryID: "q1"})
	if err != nil {
		t.Fatal(err)
	}
	// Another writer takes the next number and has not committed yet.
	inFlight := f.Bus.Batch()
	if _, err := inFlight.Append(ctx, f.Store.Library(), eventlogdomain.Event{Owner: f.owner, Kind: eventlogdomain.EventPostAdded}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.Answer(ctx, f.owner, ask.QuestionID, library.AnswerInput{Text: "yes"}); err != nil {
		t.Fatal(err)
	}
	held, err := f.Library.Responses(ctx, f.a)
	if err != nil || len(held.Items) != 0 || held.Cursor != 0 {
		t.Fatalf("responses while an earlier number is open: %+v %v", held, err)
	}
	inFlight.Commit()
	got, err := f.Library.Responses(ctx, f.a)
	if err != nil || len(got.Items) != 1 || got.Items[0].Text != "yes" || got.Cursor == 0 {
		t.Fatalf("responses after it settled: %+v %v", got, err)
	}
}
