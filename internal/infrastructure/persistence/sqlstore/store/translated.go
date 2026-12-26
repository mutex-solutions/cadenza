package store

import (
	"context"
	"database/sql"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
)

// translated runs package db's queries in another engine's SQL. The queries,
// their arguments and their columns are the same; pgstatements checks that.
type translated struct {
	db.DBTX
	statement func(name string) string
}

func (t translated) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return t.DBTX.ExecContext(ctx, t.sql(query), args...)
}

func (t translated) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	return t.DBTX.PrepareContext(ctx, t.sql(query))
}

func (t translated) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return t.DBTX.QueryContext(ctx, t.sql(query), args...)
}

func (t translated) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return t.DBTX.QueryRowContext(ctx, t.sql(query), args...)
}

// sql is the engine's text of one of package db's queries, which all start
// with "-- name: Name :kind".
func (t translated) sql(query string) string {
	rest, _ := strings.CutPrefix(query, "-- name: ")
	name, _, _ := strings.Cut(rest, " ")
	return t.statement(name)
}
