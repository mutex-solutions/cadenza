package postgres

import (
	"encoding/json"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// What a new report looks up is read from an index that holds only that, not
// from every undecided report.
func TestAReportReadsOnlyThoseOfItsPage(t *testing.T) {
	s := openTest(t)
	for _, query := range []string{
		`INSERT INTO reports (id, reason, path, name, email, details, status, created_at, shown_version)
		 SELECT n::text, 'other', '/s/' || n || '/files/x', 'A', 'a@example.com', 'd', 'received', n, 1 FROM generate_series(1, 5000) n`,
		`ANALYZE reports`,
	} {
		if _, err := s.p.ExecContext(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range storetest.ReportIndexes {
		var raw []byte
		q := storetest.NamedQuery(t, "legal.sql", name, "'5'")
		if err := s.p.QueryRowContext(t.Context(), "EXPLAIN (ANALYZE, FORMAT JSON) "+q).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var plans []struct{ Plan reportStep }
		if err := json.Unmarshal(raw, &plans); err != nil {
			t.Fatal(err)
		}
		if !plans[0].Plan.uses(want) {
			t.Errorf("%s doesn't use %s: %s", name, want, raw)
		}
	}
}

type reportStep struct {
	Index string `json:"Index Name"`
	Plans []reportStep
}

func (s reportStep) uses(index string) bool {
	for _, child := range s.Plans {
		if child.uses(index) {
			return true
		}
	}
	return s.Index == index
}
