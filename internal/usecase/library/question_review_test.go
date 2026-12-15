package library_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestReviewQuestionTakesAVerdict(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	review := &library.Question{ID: "q_1", Review: true, Status: spec.QuestionOpen}
	if err := review.Answer("", "looks good", now); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a review is not answered with text alone: %v", err)
	}
	if err := review.Decide("maybe", now); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("unknown verdict: %v", err)
	}
	if err := review.Decide(spec.VerdictApprove, now); err != nil || review.Status != spec.QuestionAnswered || review.ClosedAt == nil {
		t.Fatalf("approve: %v %+v", err, review)
	}
	if err := review.Decide(spec.VerdictApprove, now); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("deciding twice: %v", err)
	}
	if err := review.Reopen(); err != nil || review.Status != spec.QuestionOpen || review.ClosedAt != nil {
		t.Fatalf("reopen: %v %+v", err, review)
	}
	if err := review.Reopen(); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("only an answered question reopens: %v", err)
	}
	plain := &library.Question{ID: "q_2", Status: spec.QuestionOpen}
	if err := plain.Decide(spec.VerdictApprove, now); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a plain question takes no verdict: %v", err)
	}
}
