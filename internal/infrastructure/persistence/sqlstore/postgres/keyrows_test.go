package postgres

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

func TestAgentKeyRowsStayOnTheServer(t *testing.T) {
	s := openTest(t)
	storetest.KeyRows(t, s, s.p.Write)
}

func TestAgentKeyQueries(t *testing.T) {
	storetest.KeyQueries(t, inPostgres{openTest(t).p})
}

// inPostgres runs sqlc's queries in Postgres's SQL, as the store does.
type inPostgres struct{ *sqlstore.Pools }

func (p inPostgres) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return p.Pools.ExecContext(ctx, inSQL(query), args...)
}

func (p inPostgres) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return p.Pools.QueryContext(ctx, inSQL(query), args...)
}

func (p inPostgres) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return p.Pools.QueryRowContext(ctx, inSQL(query), args...)
}

func inSQL(query string) string {
	name, _, _ := strings.Cut(strings.TrimPrefix(query, "-- name: "), " ")
	return statement(name)
}
