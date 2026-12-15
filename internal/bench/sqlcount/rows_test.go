package sqlcount

import (
	"database/sql"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// columnTypes returns what database/sql reports about a query's columns.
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

func TestRowsDefaultsWithoutOptionalInterfaces(t *testing.T) {
	r := &countingRows{Rows: &bareRows{}, c: New(time.Hour)}
	if r.HasNextResultSet() || !errors.Is(r.NextResultSet(), io.EOF) || r.ColumnTypeScanType(0) != anyType || r.ColumnTypeDatabaseTypeName(0) != "" {
		t.Fatal("defaults differ from database/sql's")
	}
	if _, ok := r.ColumnTypeLength(0); ok {
		t.Fatal("length")
	}
	if _, ok := r.ColumnTypeNullable(0); ok {
		t.Fatal("nullable")
	}
	if _, _, ok := r.ColumnTypePrecisionScale(0); ok {
		t.Fatal("precision")
	}
	if err := r.Close(); err != nil || r.Close() != nil || r.c.Statements() != 1 {
		t.Fatalf("close counted %d", r.c.Statements())
	}
}
