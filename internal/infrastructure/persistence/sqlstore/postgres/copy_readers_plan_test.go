package postgres

import (
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

func TestCopyReadersPageUsesIndexOrder(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	s := openForTest(t, url)
	for _, query := range []string{
		`INSERT INTO copy_recipients (copy_id, person_id, state, prev_state, opened_at, created_at, updated_at, accepted_at)
		 SELECT '101', 'p_' || n, 'accepted', '', 0, n, n, n FROM generate_series(1, 5000) n`,
		`INSERT INTO share_profiles (owner_id, handle, name, email, who_can_send)
		 SELECT person_id, person_id, '', '', '' FROM copy_recipients`,
		`ANALYZE copy_recipients`, `ANALYZE share_profiles`,
	} {
		if _, err := s.p.ExecContext(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	plan := planWithoutScans(t, url, storetest.NamedQuery(t, "copylinks.sql", "ListCopyReaders", "'101'"))
	if strings.Contains(plan, "Sort") || !strings.Contains(plan, "copy_readers") {
		t.Errorf("reader page does not use index order:\n%s", plan)
	}
}

func TestCopySearch(t *testing.T) { storetest.CopySearch(t, openTest(t).p.Write, dialect) }
