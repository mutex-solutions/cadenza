package sqlite

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

func TestAccountBytesLookUpOnlyArtifactsOpenedFromFiles(t *testing.T) {
	plan := planOf(t, openMemory(t), sqlstore.StoredBytesByAccountSQL(dialect))
	if !strings.Contains(plan, "SEARCH settings USING COVERING INDEX") ||
		!strings.Contains(plan, "SEARCH p USING INDEX posts_thread") || strings.Contains(plan, "SCAN p") {
		t.Fatalf("account bytes must not walk the library:\n%s", plan)
	}
}

func TestAccountCountsGroupArtifactsInIndexOrder(t *testing.T) {
	plan := planOf(t, openMemory(t), storetest.NamedQuery(t, "account.sql", "CountArtifactsByAccount", "''"))
	if strings.Contains(plan, "TEMP B-TREE") {
		t.Fatalf("account counts must not sort the library:\n%s", plan)
	}
}
