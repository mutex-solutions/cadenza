package postgres

import (
	"os"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// Every upload drops its owner's old grants first: that reads only the old
// ones, not every grant of the owner.
func TestOldUploadGrantsAreFoundByTheirTime(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	openForTest(t, url)
	query := storetest.NamedQuery(t, "other.sql", "DeleteUploadGrantsBefore", "1")
	plan := planWithoutScans(t, url, strings.Replace(query, "owner_id = 1", "owner_id = 'x'", 1))
	if !strings.Contains(plan, "upload_grants_age") {
		t.Fatalf("the delete does not use upload_grants_age:\n%s", plan)
	}
}
