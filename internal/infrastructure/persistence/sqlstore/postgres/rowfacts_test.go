package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// The library rows' facts are one UNION ALL statement whose branches must
// agree on their column types, which Postgres checks and SQLite does not.
func TestLibraryRowFactsRunOnPostgres(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	ctx := context.Background()
	reset(t, url)
	s := openForTest(t, url)
	const owner = kernel.OwnerID("o_1")
	t0 := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: "s_1", MachineID: "m_1"}, "x", t0)
	must(t, s.Library().CreateThread(ctx, th))
	facts, err := s.Library().LibraryRowFacts(ctx, owner, []string{th.ID, "t_none"}, t0)
	if err != nil || len(facts) != 2 {
		t.Fatalf("facts %+v %v", facts, err)
	}
}
