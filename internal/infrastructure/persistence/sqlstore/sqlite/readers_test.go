// The session that owns an artifact and its machine must both be index lookups.

package sqlite

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

func TestReaderCountDoesNotScanSessions(t *testing.T) {
	s := openMemory(t)
	query, args := sqlstore.ActiveSessionsSQL(dialect, "o", 0, permissiondomain.ReaderSet{
		Machines: []string{"m"}, Sessions: []string{"s"},
	})
	rows, err := s.p.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		if detail == "SCAN s" || strings.HasPrefix(detail, "SCAN s ") {
			t.Errorf("reader count visits every session: %s", detail)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}
