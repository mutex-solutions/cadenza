package access_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

func TestPendingPairings(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	empty := pendingPairings(t, e)
	if empty == nil || len(empty) != 0 {
		t.Fatalf("empty pending list = %+v", empty)
	}
	waiting, err := e.Access.PairStart(ctx, "vm-03", true)
	if err != nil {
		t.Fatal(err)
	}
	approved, err := e.Access.PairStart(ctx, "box-02", true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.PairStart(ctx, "remote-box", false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.PairApprove(ctx, owner, approved.Code, "box-02"); err != nil {
		t.Fatal(err)
	}
	list := pendingPairings(t, e)
	if len(list) != 1 {
		t.Fatalf("pending = %+v, want only the unapproved private-origin pairing", list)
	}
	checkPendingPairing(t, list[0], waiting)
	e.Clock.Advance(accessdomain.PairingTTL)
	if got := pendingPairings(t, e); len(got) != 0 {
		t.Fatalf("pending after expiry = %+v", got)
	}
}

func TestPendingPairingsEmptyInPublicMode(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	if _, err := e.Access.PairStart(ctx, "vm-03", true); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Accounts.SetMode(ctx, owner, account.ModePublic); err != nil {
		t.Fatal(err)
	}
	if got := pendingPairings(t, e); len(got) != 0 {
		t.Fatalf("pending in Public mode = %+v, want none", got)
	}
}

func pendingPairings(t *testing.T, e *testkit.Env) []access.PendingPairing {
	t.Helper()
	list, err := e.Access.PendingPairings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return list.Pending
}

func checkPendingPairing(t *testing.T, p access.PendingPairing, start access.PairStartOutput) {
	t.Helper()
	if p.ID != start.PairID || p.Code != start.Code || p.Name != "vm-03" || p.Hostname != "vm-03" || p.ExpiresAt != start.Expires {
		t.Fatalf("pending pairing = %+v, start = %+v", p, start)
	}
}
