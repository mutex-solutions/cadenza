package postgres

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// The text of a reported page is kept once a version.
func TestAReportedTextIsKeptOnce(t *testing.T) {
	s := openEmpty(t)
	storetest.ReportedText(t, s, textsKept(t, s))
}

// Reports about one page at the same moment all show its text.
func TestReportsAtOnceShareTheText(t *testing.T) {
	s := openEmpty(t)
	storetest.ReportsAtOnce(t, s, textsKept(t, s))
}

func textsKept(t *testing.T, s *Store) func() int {
	return func() (n int) {
		t.Helper()
		if err := s.p.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM reports WHERE shown_summary <> ''").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
}
