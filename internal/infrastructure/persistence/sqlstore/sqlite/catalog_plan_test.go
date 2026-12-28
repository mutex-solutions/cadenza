package sqlite

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// A template's page takes the newest uses from their index, already in order.
func TestATemplatesUsesComeFromTheirIndex(t *testing.T) {
	got := planOf(t, openMemory(t), storetest.NamedQuery(t, "catalog.sql", "CatalogThreads", "'100'"))
	if !strings.Contains(got, "catalog_uses_newest") || strings.Contains(got, "SCAN") || strings.Contains(got, "TEMP B-TREE") {
		t.Fatalf("a template's uses are not read in order from catalog_uses_newest:\n%s", got)
	}
}
