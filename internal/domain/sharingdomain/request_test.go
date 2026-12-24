package sharingdomain

import (
	"strings"
	"testing"
	"time"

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

// A waiting request covers an ask for the same kind of copy, the same place
// and its version or an older one; the same place alone is what a no covers.
func TestCoversIsPlaceModeAndNoNewerVersion(t *testing.T) {
	ask := func(to string, version int, sync bool) *PublishRequest {
		return &PublishRequest{ArtifactID: "t_1", Dest: DestPerson, To: to, Version: version, Sync: sync}
	}
	r := ask("@bao", 2, false)
	for _, c := range []struct {
		name         string
		r, o         *PublishRequest
		covers, same bool
	}{
		{"another spelling", r, ask(" Bao", 2, false), true, true},
		{"an older version", r, ask("@bao", 1, false), true, true},
		{"a newer version", r, ask("@bao", 3, false), false, true},
		{"keeps up to date", r, ask("@bao", 2, true), false, true},
		{"a request from before versions", ask("@bao", 0, false), ask("@bao", 3, false), true, true},
		{"another person", r, ask("@chi", 2, false), false, false},
	} {
		if got := c.r.Covers(c.o); got != c.covers {
			t.Errorf("%s: covers %v, want %v", c.name, got, c.covers)
		}
		if got := c.r.SamePlace(c.o); got != c.same {
			t.Errorf("%s: same place %v, want %v", c.name, got, c.same)
		}
	}
}

// The owner's newest answer counts: a yes after a no lifts it.
func TestRefusedLast(t *testing.T) {
	no := PublishRequest{Status: RequestDenied, DecidedAt: now}
	yes := func(d time.Duration) PublishRequest {
		return PublishRequest{Status: RequestAllowed, DecidedAt: now.Add(d)}
	}
	for name, c := range map[string]struct {
		in   []PublishRequest
		want bool
	}{
		"nothing answered": {[]PublishRequest{{Status: RequestOpen}, {Status: RequestExpired}}, false},
		"a no":             {[]PublishRequest{{Status: RequestOpen}, no}, true},
		"a yes, then a no": {[]PublishRequest{yes(-time.Second), no}, true},
		"a no, then a yes": {[]PublishRequest{yes(time.Second), no}, false},
	} {
		if got := RefusedLast(c.in); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
