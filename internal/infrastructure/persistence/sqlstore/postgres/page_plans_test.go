// Counting actual star probes catches a whole-library lookup on a small page.
package postgres

import (
	"encoding/json"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestPageStarProbes(t *testing.T) {
	s := openTest(t)
	for _, query := range []string{
		`INSERT INTO threads(id,owner_id,session_id,machine_id,title,status,next_seq,created_at,updated_at)
		 SELECT n::text,'o','','','','open',1,n,n FROM generate_series(1,5000) n`,
		`INSERT INTO stars(owner_id,artifact_id,created_at) SELECT owner_id,id,updated_at FROM threads`,
		`ANALYZE threads`, `ANALYZE stars`,
	} {
		if _, err := s.p.ExecContext(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	for _, after := range []*library.Cursor{nil, {UpdatedAt: 1000, ID: "1000"}} {
		q, args := sqlstore.LibraryPageSQL(dialect, "o", library.PageQuery{After: after, Limit: 10})
		var raw []byte
		if err := s.p.QueryRowContext(t.Context(), "EXPLAIN (ANALYZE, FORMAT JSON) "+q, args...).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var plans []struct{ Plan pageStep }
		if err := json.Unmarshal(raw, &plans); err != nil {
			t.Fatal(err)
		}
		if got := plans[0].Plan.rowsOf("stars"); got != 10 {
			t.Errorf("page read %d stars, want 10", got)
		}
	}
}

type pageStep struct {
	Relation string  `json:"Relation Name"`
	Loops    int     `json:"Actual Loops"`
	Rows     float64 `json:"Actual Rows"`
	Plans    []pageStep
}

// rowsOf is how many rows the plan took from a table.
func (s pageStep) rowsOf(table string) int {
	if s.Relation == table {
		return int(s.Rows * float64(s.Loops))
	}
	n := 0
	for _, child := range s.Plans {
		n += child.rowsOf(table)
	}
	return n
}
