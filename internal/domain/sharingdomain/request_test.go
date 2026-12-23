package sharingdomain

import (
	"strings"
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

func TestCleanReasonIsOneBoundedParagraph(t *testing.T) {
	if got, err := CleanReason("  the finance\n\n\n team\tasked  "); err != nil || got != "the finance team asked" {
		t.Fatalf("clean: %q %v", got, err)
	}
	long := strings.Repeat("ệ", MaxReason)
	if got, err := CleanReason(long); err != nil || got != long {
		t.Fatalf("at the limit: %d bytes %v", len(got), err)
	}
	if _, err := CleanReason(long + "x"); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("over the limit: %v", err)
	}
	if _, err := CleanReason("a\x00b"); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a NUL byte: %v", err)
	}
}

// Only a no can be taken back: a yes has sent the copy already.
func TestOnlyANoReopens(t *testing.T) {
	for status, ok := range map[string]bool{RequestDenied: true, RequestOpen: false, RequestPublishing: false, RequestAllowed: false, RequestExpired: false} {
		err := (&PublishRequest{Status: status}).CheckReopen()
		if ok != (err == nil) || (err != nil && !kernel.Is(err, kernel.KindConflict)) {
			t.Errorf("reopen a request that is %s: %v", status, err)
		}
	}
}
