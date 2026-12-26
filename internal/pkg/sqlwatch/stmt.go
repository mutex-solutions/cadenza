package sqlwatch

import (
	"context"
	"database/sql/driver"
	"time"
)

// countingStmt counts each execution of a prepared statement.
type countingStmt struct {
	driver.Stmt
	c     *Watch
	query string
}

func (s *countingStmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	start := time.Now()
	var res driver.Result
	var err error
	if e, ok := s.Stmt.(driver.StmtExecContext); ok {
		res, err = e.ExecContext(ctx, args)
	} else {
		res, err = s.Stmt.Exec(values(args)) //nolint:staticcheck // fallback for drivers without ExecContext
	}
	s.c.Observe(ctx, s.query, start)
	s.c.record(ctx, s.query, args, res)
	return res, err
}

func (s *countingStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	start := time.Now()
	var rows driver.Rows
	var err error
	if q, ok := s.Stmt.(driver.StmtQueryContext); ok {
		rows, err = q.QueryContext(ctx, args)
	} else {
		rows, err = s.Stmt.Query(values(args)) //nolint:staticcheck // fallback for drivers without QueryContext
	}
	s.c.record(ctx, s.query, args, nil)
	if err != nil {
		s.c.Observe(ctx, s.query, start)
		return nil, err
	}
	return &countingRows{Rows: rows, c: s.c, call: ctx, query: s.query, start: start}, nil
}

func (s *countingStmt) CheckNamedValue(nv *driver.NamedValue) error {
	if ch, ok := s.Stmt.(driver.NamedValueChecker); ok {
		return ch.CheckNamedValue(nv)
	}
	return driver.ErrSkip
}

func values(args []driver.NamedValue) []driver.Value {
	out := make([]driver.Value, len(args))
	for i, a := range args {
		out[i] = a.Value
	}
	return out
}
