package sqlwatch

import (
	"context"
	"database/sql/driver"
	"io"
	"reflect"
	"time"
)

// anyType is what database/sql reports as a column's scan type when the
// driver does not say.
var anyType = reflect.TypeFor[any]()

// countingRows times a query until its rows are closed, so reading the
// results counts as part of the statement. It forwards every optional rows
// interface; where the driver lacks one it answers as database/sql would.
type countingRows struct {
	driver.Rows
	c      *Watch
	call   context.Context //nolint:containedctx // only until the rows of this query close
	query  string
	start  time.Time
	closed bool
}

func (r *countingRows) Close() error {
	if !r.closed {
		r.closed = true
		r.c.Observe(r.call, r.query, r.start)
	}
	return r.Rows.Close()
}

func (r *countingRows) HasNextResultSet() bool {
	if n, ok := r.Rows.(driver.RowsNextResultSet); ok {
		return n.HasNextResultSet()
	}
	return false
}

func (r *countingRows) NextResultSet() error {
	if n, ok := r.Rows.(driver.RowsNextResultSet); ok {
		return n.NextResultSet()
	}
	return io.EOF
}

func (r *countingRows) ColumnTypeScanType(i int) reflect.Type {
	if c, ok := r.Rows.(driver.RowsColumnTypeScanType); ok {
		return c.ColumnTypeScanType(i)
	}
	return anyType
}

func (r *countingRows) ColumnTypeDatabaseTypeName(i int) string {
	if c, ok := r.Rows.(driver.RowsColumnTypeDatabaseTypeName); ok {
		return c.ColumnTypeDatabaseTypeName(i)
	}
	return ""
}

func (r *countingRows) ColumnTypeLength(i int) (int64, bool) {
	if c, ok := r.Rows.(driver.RowsColumnTypeLength); ok {
		return c.ColumnTypeLength(i)
	}
	return 0, false
}

func (r *countingRows) ColumnTypeNullable(i int) (nullable, ok bool) {
	if c, has := r.Rows.(driver.RowsColumnTypeNullable); has {
		return c.ColumnTypeNullable(i)
	}
	return false, false
}

func (r *countingRows) ColumnTypePrecisionScale(i int) (precision, scale int64, ok bool) {
	if c, has := r.Rows.(driver.RowsColumnTypePrecisionScale); has {
		return c.ColumnTypePrecisionScale(i)
	}
	return 0, 0, false
}
