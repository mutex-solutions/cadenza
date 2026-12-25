package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

// testOwnerPasskeysRemoved: every passkey of the owner goes, and nobody else's.
func testOwnerPasskeysRemoved(t *testing.T, s Store) {
	t.Helper()
	a, clock := s.Access(), kernel.NewFakeClock(t0)
	must(t, access.NewService(a, clock, eventlog.NewBus(0)).Setup(ctx, "correct horse battery"))
	o, err := a.GetOwner(ctx)
	must(t, err)
	must(t, a.CreateSigninAccount(ctx, &access.Account{ID: "o_2", Email: "you@example.com", Role: access.AccountMember, CreatedAt: t0}))
	for id, account := range map[byte]kernel.OwnerID{1: o.ID, 2: o.ID, 3: "o_2"} {
		must(t, a.CreatePasskey(ctx, &access.Passkey{ID: []byte{id}, Account: account, PublicKey: []byte{9}, AAGUID: make([]byte, 16),
			CreatedAt: t0, LastUsedAt: t0}))
	}
	got, err := access.NewSignin(access.SigninDeps{Store: a, Clock: clock, Pub: eventlog.NewBus(0)}).RemoveOwnerPasskeys(ctx)
	if err != nil || got.Removed != 2 {
		t.Fatalf("removed %+v, %v", got, err)
	}
	mine, err := a.ListPasskeys(ctx, o.ID)
	must(t, err)
	theirs, err := a.ListPasskeys(ctx, "o_2")
	must(t, err)
	if len(mine) != 0 || len(theirs) != 1 {
		t.Fatalf("left: %d of the owner's, %d of the member's", len(mine), len(theirs))
	}
}
