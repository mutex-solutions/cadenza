package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// testOldPairings: pairings whose code expired before a time go, whatever
// became of them, but for an approved one that nobody has picked up.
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
	if n, err := a.DeleteOldPairings(ctx, t0); err != nil || n != len(gone) {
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
}
