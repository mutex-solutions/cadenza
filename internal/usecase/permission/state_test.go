package permission

import (
	"errors"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// An agent follows its own request until the owner answers (cadenza open
// --wait); anyone else's is "not found".
func TestRequestStateFollowsTheOwnersAnswer(t *testing.T) {
	for decision, want := range map[string]string{
		permissiondomain.DecisionAllow: permissiondomain.OpenReadable, permissiondomain.DecisionAllowSession: permissiondomain.OpenReadable,
		permissiondomain.DecisionDeny: permissiondomain.OpenDenied, permissiondomain.DecisionDenyMuteSession: permissiondomain.OpenDenied,
	} {
		f := newFixture()
		req, err := f.svc.Request(ctx, s3, canvas, "", false)
		if err != nil {
			t.Fatal(err)
		}
		if st, err := f.svc.RequestState(ctx, s3, req.RequestID); err != nil || st.Status != permissiondomain.OpenWaiting || st.RequestID != req.RequestID {
			t.Fatalf("open: %+v %v", st, err)
		}
		if err := f.svc.DecideRequest(ctx, owner, req.RequestID, decision); err != nil {
			t.Fatal(err)
		}
		if st, err := f.svc.RequestState(ctx, s3, req.RequestID); err != nil || st.Status != want {
			t.Fatalf("%s: %+v %v", decision, st, err)
		}
	}
	f := newFixture()
	req, _ := f.svc.Request(ctx, s3, canvas, "", false)
	f.clock.Advance(RequestTTL)
	if st, _ := f.svc.RequestState(ctx, s3, req.RequestID); st.Status != permissiondomain.OpenExpired {
		t.Fatalf("unanswered for a day: %+v", st)
	}
	_, otherErr := f.svc.RequestState(ctx, s2, req.RequestID)
	_, missingErr := f.svc.RequestState(ctx, s3, "ar_missing")
	if !kernel.Is(otherErr, kernel.KindNotFound) || !kernel.Is(missingErr, kernel.KindNotFound) {
		t.Fatalf("another session's request is not found: %v, %v", otherErr, missingErr)
	}
}

// The refusals an agent meets say why and what to do instead.
func TestRefusalsSayTheFix(t *testing.T) {
	f := newFixture()
	for i := range MaxOpenPerSession {
		if _, err := f.svc.Request(ctx, s3, art(i), "", false); err != nil {
			t.Fatal(err)
		}
	}
	_, err := f.svc.Request(ctx, s3, art(5), "", false)
	if !strings.Contains(err.Error(), "(the limit is 5)") || !strings.Contains(fixOf(err), "cadenza list") {
		t.Fatalf("the 6th request: %v", err)
	}
	if fix := fixOf(NotReadable("t_1")); !strings.Contains(fix, "cadenza open t_1") {
		t.Fatalf("not readable says how to ask: %q", fix)
	}
	if fix := fixOf(muted()); !strings.Contains(fix, "don't ask again") {
		t.Fatalf("muted: %q", fix)
	}
}

// fixOf is the fix text of a kernel error, "" for any other.
func fixOf(err error) string {
	var ke *kernel.Error
	if errors.As(err, &ke) {
		return ke.Fix
	}
	return ""
}
