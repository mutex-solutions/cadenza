package sqlite

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// A page of the admins' log is read from the index of its times, and each
// account and invite it names by its id: no table is read whole.
func TestAPageOfTheAdminLogReadsNoWholeTable(t *testing.T) {
	plan := planOf(t, openMemory(t), storetest.NamedQuery(t, "account.sql", "ListAdminActions", "1"))
	if strings.Contains(plan, "SCAN") || !strings.Contains(plan, "SEARCH l USING INDEX admin_log_at (at<?)") {
		t.Fatalf("plan:\n%s", plan)
	}
}
