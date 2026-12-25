package library_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// One session has at most MaxOpenQuestions questions waiting for its human,
// over all its posts. A post or an ask that would pass the limit is refused
// whole and says how many are open; a withdrawn question makes room again,
// and another session has its own count.
func TestASessionsOpenQuestionsAreLimited(t *testing.T) {
	f := setup(t)
	var last library.ShowOutput
	for i := range library.MaxOpenQuestions / library.MaxPostQuestions {
		last = f.postAsking(t, fmt.Sprintf("r%d", i), manyQuestions(library.MaxPostQuestions))
	}
	post := func(a library.Actor, retry string, n int) error {
		_, err := f.Library.Show(ctx, a, library.ShowInput{Title: "One more", RetryID: retry,
			Attachments: []library.AttachmentInput{f.uiChange(t)}, Questions: manyQuestions(n)})
		return err
	}
	err := post(f.a, "over", 1)
	if !kernel.Is(err, kernel.KindInvalid) || !strings.Contains(err.Error(), fmt.Sprint(library.MaxOpenQuestions)) {
		t.Fatalf("a post past the limit: %v", err)
	}
	if page, lerr := f.Library.Library(ctx, f.owner, library.Query{}); lerr != nil || len(page.Items) != library.MaxOpenQuestions/library.MaxPostQuestions {
		t.Fatalf("the refused post left something: %d artifacts, %v", len(page.Items), lerr)
	}
	_, err = f.Library.Ask(ctx, f.a, library.AskInput{Text: "And this?", Choices: []string{"A", "B"}, ThreadID: last.ThreadID, RetryID: "ask-over"})
	if !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("an ask past the limit: %v", err)
	}
	_, other := f.Session(t, f.mk, "session-2")
	mustOK(t, post(other, "other", 1))
	_, err = f.Library.Withdraw(ctx, f.a, library.WithdrawInput{IDs: last.QuestionIDs[:2]})
	mustOK(t, err)
	mustOK(t, post(f.a, "room", 2))
	if err := post(f.a, "over-again", 1); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a post past the limit after the room was used: %v", err)
	}
}
