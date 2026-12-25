package sqlite

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// Every upload drops its owner's old grants first: that reads only the old
// ones, not every grant of the owner.
func TestOldUploadGrantsAreFoundByTheirTime(t *testing.T) {
	s := openMemory(t)
	plan := planOf(t, s, storetest.NamedQuery(t, "other.sql", "DeleteUploadGrantsBefore", "'x'"))
	if want := "upload_grants_age (owner_id=? AND created_at<?)"; !strings.Contains(plan, want) {
		t.Fatalf("want %q in the plan:\n%s", want, plan)
	}
}
