package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// testOldPairings: pairings whose code expired before a time go, whatever
// became of them. An approved one that nobody has picked up goes later, with
// its machine; one that was picked up keeps it.
func testOldPairings(t *testing.T, s Store) {
	a := s.Access()
	add := func(status string, expires time.Time) string {
		t.Helper()
		p := &accessdomain.Pairing{ID: kernel.NewID("pr"), Code: accessdomain.NewPairingCode(), SecretHash: kernel.NewID("h"), Hostname: "vm",
			Status: status, CreatedAt: t0, ExpiresAt: expires}
		must(t, a.CreatePairing(ctx, p))
		return p.ID
	}
	old, at := t0.Add(-time.Millisecond), t0
	gone := []string{add(accessdomain.PairingPending, old), add(accessdomain.PairingClaimed, old)}
	kept := []string{add(accessdomain.PairingApproved, old), add(accessdomain.PairingPending, at), add(accessdomain.PairingClaimed, at)}
	if n, err := a.DeleteOldPairings(ctx, t0, old); err != nil || n != len(gone) {
		t.Fatalf("deleted %d, %v; want %d", n, err, len(gone))
	}
	for _, id := range gone {
		if _, err := a.GetPairing(ctx, id); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("an old pairing: %v", err)
		}
	}
	for _, id := range kept {
		if _, err := a.GetPairing(ctx, id); err != nil {
			t.Errorf("a pairing to keep: %v", err)
		}
	}

	machine := func(key, pairing string) string {
		t.Helper()
		m := &accessdomain.Machine{ID: kernel.NewID("m"), Owner: owner, Name: kernel.NewID("vm"), KeyHash: key, CreatedAt: t0, LastSeenAt: t0}
		must(t, a.CreateMachine(ctx, m))
		p, err := a.GetPairing(ctx, pairing)
		must(t, err)
		p.Owner, p.MachineID, p.Status = owner, m.ID, accessdomain.PairingApproved
		must(t, a.UpdatePairing(ctx, p, p.Status))
		return m.ID
	}
	never, still := machine("unclaimed:"+kept[0], kept[0]), add(accessdomain.PairingApproved, at)
	waits := machine("unclaimed:"+still, still)
	if n, err := a.DeleteOldPairings(ctx, old, t0); err != nil || n != 1 {
		t.Fatalf("deleted %d, %v; want the one nobody picked up", n, err)
	}
	left, err := a.ListMachines(ctx, owner)
	must(t, err)
	if len(left) != 1 || left[0].ID != waits {
		t.Errorf("machines %+v, want only %s and not %s", left, waits, never)
	}
}
