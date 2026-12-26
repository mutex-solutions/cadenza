package sqlcount

import (
	"database/sql"

	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

func columnTypes(t *testing.T, db *sql.DB) []*sql.ColumnType {
	t.Helper()
	rows, err := db.Query(`SELECT 7 AS n, 'x' AS s`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	ct, err := rows.ColumnTypes()
	if err != nil {
		t.Fatal(err)
	}
	if rows.NextResultSet() {
		t.Fatal("a single SELECT has one result set")
	}
	return ct
}

func TestRowsForwardColumnTypes(t *testing.T) {
	plain, err := sqlstore.OpenDB("sqlite", "file:plain?mode=memory", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer plain.Close()
	counted := openCounted(t, New(time.Hour))
	want, got := columnTypes(t, plain), columnTypes(t, counted)
	for i := range want {
		wn, wok := want[i].Nullable()
		gn, gok := got[i].Nullable()
		if want[i].DatabaseTypeName() != got[i].DatabaseTypeName() || want[i].ScanType() != got[i].ScanType() || wn != gn || wok != gok {
			t.Fatalf("column %d: plain %+v, counted %+v", i, want[i], got[i])
		}
	}
}
