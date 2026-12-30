package postgres

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
)

// Connections opened while the database took no writes still refuse them once
// it does: after the first refusal none of them is used again.
func TestWritesGoOnWhenReadOnlyEnds(t *testing.T) {
	s, _, admin := openAwayStore(t)
	ctx := context.Background()
	admin("D SET default_transaction_read_only = on")
	fresh(t, s, 8)
	wantAway(t, "read-only", s.Settings().SetSetting(ctx, "k", "1"), kernel.ReasonDatabaseAway)
	if _, err := s.Settings().GetSetting(ctx, "k"); kernel.DatabaseAway(err) {
		t.Fatalf("reading while read-only: %v", err)
	}
	fresh(t, s, 8)
	wantAway(t, "still read-only", s.Access().InTx(ctx, func(access.Repo) error { return s.Settings().SetSetting(ctx, "k", "2") }), kernel.ReasonDatabaseAway)
	admin("D RESET default_transaction_read_only")
	for i := range 8 {
		if err := s.Settings().SetSetting(ctx, "k", "3"); err != nil {
			t.Fatalf("write %d after it ended: %v", i, err)
		}
	}
}
