package access_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
)

const day = 24 * time.Hour

func TestActiveBrowserSessionRenewsUpToTheHardLimit(t *testing.T) {
	e := testkit.New(t)
	_, tok := e.Owner(t)

	// Early on nothing moves.
	e.Clock.Advance(5 * day)
	if p, err := e.Access.Authenticate(ctx, tok); err != nil || !p.CookieUntil.IsZero() {
		t.Fatalf("day 5: %+v %v", p, err)
	}
	// Used every 20 days, the session keeps going past its first 30 days.
	for i := 0; i < 3; i++ {
		e.Clock.Advance(20 * day)
		p, err := e.Access.Authenticate(ctx, tok)
		if err != nil {
			t.Fatalf("renewal %d: %v", i, err)
		}
		if p.CookieUntil.IsZero() {
			t.Fatalf("renewal %d: the cookie was not renewed", i)
		}
	}
	// Day 65 now; the hard limit is day 90 from sign-in.
	e.Clock.Advance(24 * day)
	if _, err := e.Access.Authenticate(ctx, tok); err != nil {
		t.Fatalf("day 89: %v", err)
	}
	e.Clock.Advance(day)
	_, err := e.Access.Authenticate(ctx, tok)
	wantKind(t, err, kernel.KindUnauthorized)
}

func TestUnusedBrowserSessionStillEndsAfter30Days(t *testing.T) {
	e := testkit.New(t)
	_, tok := e.Owner(t)
	e.Clock.Advance(accessdomain.WebSessionTTL)
	_, err := e.Access.Authenticate(ctx, tok)
	wantKind(t, err, kernel.KindUnauthorized)
}

func TestMachineKeyEndsAfter90DaysUnused(t *testing.T) {
	e := testkit.New(t)
	mk := e.Machine(t, "vm-03")
	if _, err := e.Access.Authenticate(ctx, mk); err != nil {
		t.Fatal(err)
	}
	// Used now and then, it keeps working.
	e.Clock.Advance(80 * day)
	if _, err := e.Access.Authenticate(ctx, mk); err != nil {
		t.Fatalf("after 80 days: %v", err)
	}
	e.Clock.Advance(accessdomain.MachineIdleTTL - time.Minute)
	if _, err := e.Access.Authenticate(ctx, mk); err != nil {
		t.Fatalf("just under 90 days unused: %v", err)
	}
	e.Clock.Advance(accessdomain.MachineIdleTTL)
	_, err := e.Access.Authenticate(ctx, mk)
	wantKind(t, err, kernel.KindUnauthorized)
}
