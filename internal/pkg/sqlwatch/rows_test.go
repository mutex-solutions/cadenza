package sqlwatch

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"testing"
	"time"
)

type bareRows struct{ driver.Rows }

func (*bareRows) Close() error { return nil }
func TestRowsDefaultsWithoutOptionalInterfaces(t *testing.T) {
	n := 0
	r := &countingRows{Rows: &bareRows{}, c: &Watch{Observe: func(context.Context, string, time.Time) { n++ }}}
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
	if err := r.Close(); err != nil || r.Close() != nil || n != 1 {
		t.Fatalf("close counted %d", n)
	}
}
