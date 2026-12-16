package sharingdomain

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestPublishRequestDecidesOnce(t *testing.T) {
	r := &PublishRequest{Status: RequestOpen}
	if err := r.Decide("maybe", now); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("unknown answer: %v", err)
	}
	if err := r.Decide(PublishAllow, now); err != nil || r.Status != RequestAllowed || !r.DecidedAt.Equal(now) {
		t.Fatalf("allow: %+v %v", r, err)
	}
	if err := r.Decide(PublishDeny, now); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("answered twice: %v", err)
	}
}

func TestPublishRequestClaimsAllowOnce(t *testing.T) {
	r := &PublishRequest{Status: RequestOpen}
	if err := r.ClaimAllow(now); err != nil || r.Status != RequestPublishing || !r.DecidedAt.Equal(now) {
		t.Fatalf("claim: %+v %v", r, err)
	}
	if err := r.ClaimAllow(now); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("claimed twice: %v", err)
	}
	if err := r.Decide(PublishDeny, now); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("deny after claim: %v", err)
	}
}

func TestCheckOpenLimitsEachSession(t *testing.T) {
	open := make([]PublishRequest, MaxOpenPerSession)
	for i := range open {
		open[i].SessionID = "s1"
	}
	if err := CheckOpen(open, "s1"); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("too many: %v", err)
	}
	if err := CheckOpen(open, "s2"); err != nil {
		t.Fatalf("another session: %v", err)
	}
}
