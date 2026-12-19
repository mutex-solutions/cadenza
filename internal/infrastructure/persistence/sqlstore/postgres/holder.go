package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// writerHolderQuery finds the session holding the writer lock and what
// pg_stat_activity shows of it. Sessions of other roles show only their pid
// unless this role may see them (pg_read_all_stats).
const writerHolderQuery = `SELECT l.pid,
  coalesce(a.application_name, ''), coalesce(host(a.client_addr), ''), coalesce(a.state, ''),
  a.backend_start, a.state_change, now()
FROM pg_locks l LEFT JOIN pg_stat_activity a ON a.pid = l.pid
WHERE l.locktype = 'advisory' AND l.granted AND l.objsubid = 1
  AND l.database = (SELECT oid FROM pg_database WHERE datname = current_database())
  AND ((l.classid::bigint << 32) | l.objid::bigint) = $1
LIMIT 1`

// writerHolder is the session holding the writer lock, as Postgres shows it.
type writerHolder struct {
	PID         int32
	Application string
	Client      string
	State       string
	Started     sql.NullTime // backend_start
	Changed     sql.NullTime // state_change
	Now         time.Time
}

// String describes the holder for the person reading the log.
func (h writerHolder) String() string {
	parts := []string{fmt.Sprintf("backend pid %d", h.PID)}
	if h.Application != "" {
		parts = append(parts, "application "+h.Application)
	}
	if h.Client != "" {
		parts = append(parts, "client "+h.Client)
	}
	if h.State != "" {
		s := "state " + h.State
		if h.Changed.Valid {
			s += " for " + h.Now.Sub(h.Changed.Time).Round(time.Second).String()
		}
		parts = append(parts, s)
	}
	if h.Started.Valid {
		parts = append(parts, "connected "+h.Now.Sub(h.Started.Time).Round(time.Second).String()+" ago")
	}
	return strings.Join(parts, ", ")
}

// queryer runs one query; *sql.Conn and *sql.DB both do.
type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// heldByError is the refusal naming the session that holds the writer lock,
// or saying why it could not be found (released meanwhile, or not visible to
// this role).
func heldByError(ctx context.Context, q queryer) error {
	var h writerHolder
	err := q.QueryRowContext(ctx, writerHolderQuery, writerLockKey).
		Scan(&h.PID, &h.Application, &h.Client, &h.State, &h.Started, &h.Changed, &h.Now)
	if err != nil {
		return sqlstore.OtherWriterHeldBy(fmt.Sprintf("a session that could not be looked up (%v)", err), 0)
	}
	return sqlstore.OtherWriterHeldBy(h.String(), h.PID)
}
