package library_test

import (
	"regexp"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// What done says to run must work, also when the open question is a review:
// withdraw takes a review only by its own id, not by its post.
func TestDoneNamesAWithdrawThatWorksForAReview(t *testing.T) {
	f := setup(t)
	post, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", RetryID: "r1", Review: true,
		Attachments: []library.AttachmentInput{f.uiChange(t)}})
	mustOK(t, err)
	out, err := f.Library.Done(ctx, f.a, post.ThreadID, "")
	mustOK(t, err)
	said := regexp.MustCompile("`cadenza withdraw ([^`]+)`").FindStringSubmatch(out.NextStep)
	if out.OpenQuestions != 1 || said == nil {
		t.Fatalf("done said %+v", out)
	}
	if _, err := f.Library.Withdraw(ctx, f.a, library.WithdrawInput{IDs: said[1:]}); err != nil {
		t.Errorf("done said to run `cadenza withdraw %s`, which answers: %v", said[1], err)
	}
}
