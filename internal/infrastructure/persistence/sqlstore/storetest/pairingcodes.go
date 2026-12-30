package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

func testPairingCodes(t *testing.T, s Store) {
	a := s.Access()
	must(t, a.CreateOwner(ctx, &accessdomain.Owner{ID: owner, CreatedAt: t0}))
	for i, id := range []string{"pr_first", "pr_next"} {
		must(t, a.CreatePairing(ctx, &accessdomain.Pairing{ID: id, Code: "AAA-BBB", Status: accessdomain.PairingPending,
			CreatedAt: t0.Add(time.Duration(i) * time.Second), ExpiresAt: t0.Add(time.Minute)}))
	}
	svc := access.NewService(a, kernel.NewFakeClock(t0.Add(time.Second)), eventlog.NewBus(0))
	if _, err := svc.PairApprove(ctx, owner, "AAA-BBB", "box"); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("ambiguous pairing: expected conflict, got %v", err)
	}
}
