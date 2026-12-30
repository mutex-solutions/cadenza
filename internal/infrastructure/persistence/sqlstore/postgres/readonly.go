package postgres

import (
	"sync/atomic"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// readOnlyTransaction is SQLSTATE read_only_sql_transaction.
const readOnlyTransaction = "25006"

// bornKey names in a connection's CustomData how many refusals there had been
// when it was opened.
const bornKey = "cadenza.born"

// readOnlySessions throws away the pool's connections once one of them was
// refused a write because its session is read-only. A session keeps that
// setting after the database takes writes again, so every connection opened
// before the refusal may still refuse them; a new one asks the database anew.
type readOnlySessions struct{ refusals atomic.Int64 }

// watch has cfg's connections tell of a refused write, and closes the refused
// one at once.
func (r *readOnlySessions) watch(cfg *pgx.ConnConfig) {
	next := cfg.OnPgError
	cfg.OnPgError = func(c *pgconn.PgConn, err *pgconn.PgError) bool {
		if err.Code == readOnlyTransaction {
			r.refusals.Add(1)
			return false
		}
		return next == nil || next(c, err)
	}
}

func (r *readOnlySessions) opened(c *pgconn.PgConn) { c.CustomData()[bornKey] = r.refusals.Load() }

func (r *readOnlySessions) outdated(c *pgconn.PgConn) bool {
	born, _ := c.CustomData()[bornKey].(int64)
	return born < r.refusals.Load()
}
