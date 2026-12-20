package access_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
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

// An open event stream checks the session every few seconds; those checks
// alone must not keep an unattended browser signed in (review of #206).
func TestStreamChecksDontRenewTheSession(t *testing.T) {
	e := testkit.New(t)
	_, tok := e.Owner(t)
	for i := 0; i < 5; i++ {
		e.Clock.Advance(5 * day)
		if err := e.Access.StillSignedIn(ctx, tok); err != nil {
			t.Fatalf("day %d: %v", 5*(i+1), err)
		}
	}
	// Day 25 and never really used: it still ends 30 days after sign-in.
	e.Clock.Advance(accessdomain.WebSessionTTL - 25*day)
	wantKind(t, e.Access.StillSignedIn(ctx, tok), kernel.KindUnauthorized)
}

// A disabled account's session is refused without being renewed: enabling
// the account again doesn't bring back a session that has run out meanwhile.
func TestDisabledAccountsSessionIsNotRenewed(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	id, tok := e.Member(t, "mai@acme.dev", "member")
	e.Clock.Advance(20 * day)
	must(t, e.Accounts.Suspend(ctx, owner, id, account.SuspendInput{Suspended: true}))
	_, err := e.Access.Authenticate(ctx, tok)
	wantKind(t, err, kernel.KindForbidden)
	must(t, e.Accounts.Suspend(ctx, owner, id, account.SuspendInput{Suspended: false}))
	e.Clock.Advance(11 * day)
	_, err = e.Access.Authenticate(ctx, tok)
	wantKind(t, err, kernel.KindUnauthorized)
}
