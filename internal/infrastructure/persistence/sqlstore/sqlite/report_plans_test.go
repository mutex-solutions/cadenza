package sqlite

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// What a new report looks up is found by an index that holds only that, not
// among every undecided report.
func TestAReportReadsOnlyThoseOfItsPage(t *testing.T) {
	s := openMemory(t)
	for name, want := range storetest.ReportIndexes {
		if got := planOf(t, s, storetest.NamedQuery(t, "legal.sql", name, "'5'")); !strings.Contains(got, want) {
			t.Errorf("%s doesn't use %s:\n%s", name, want, got)
		}
	}
}
