package postgres

import (
	"encoding/json"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// A template's page reads the 100 newest uses and their artifacts, not one row
// more for the 5,000 there are: also right after the upgrade, before
// PostgreSQL has counted the new table.
func TestATemplatesPageReadsOnlyTheNewestUses(t *testing.T) {
	s := openTest(t)
	fill := []string{
		`INSERT INTO threads(id,owner_id,session_id,machine_id,title,status,next_seq,created_at,updated_at)
		 SELECT n::text,'100','','','','open',1,n,n FROM generate_series(1,5000) n`,
		`INSERT INTO catalog_uses(owner_id,name,thread_id,used_at) SELECT owner_id,'100',id,updated_at FROM threads`,
		`ANALYZE threads`,
	}
	for _, more := range [][]string{fill, {`ANALYZE catalog_uses`}} {
		for _, q := range more {
			if _, err := s.p.ExecContext(t.Context(), q); err != nil {
				t.Fatal(err)
			}
		}
		// The owner, the name and the limit are all 100 here.
		var raw []byte
		q := storetest.NamedQuery(t, "catalog.sql", "CatalogThreads", "'100'")
		if err := s.p.QueryRowContext(t.Context(), "EXPLAIN (ANALYZE, FORMAT JSON) "+q).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var plans []struct{ Plan pageStep }
		if err := json.Unmarshal(raw, &plans); err != nil {
			t.Fatal(err)
		}
		if got := plans[0].Plan.rowsOf("catalog_uses") + plans[0].Plan.rowsOf("threads"); got != 200 {
			t.Errorf("the page read %d rows, want 200\n%s", got, raw)
		}
	}
}
