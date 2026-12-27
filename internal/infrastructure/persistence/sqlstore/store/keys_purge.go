package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// The service asks for this inside a transaction, where the compiler can't
// check it.
var _ keyuse.PurgeRepo = (*repo)(nil)

// ComputersWithOpenKeyRequests are those of every account.
func (r *repo) ComputersWithOpenKeyRequests(ctx context.Context) ([]keyuse.Computer, error) {
	rows, err := r.q.ListComputersWithOpenKeyRequests(ctx)
	out := make([]keyuse.Computer, len(rows))
	for i, c := range rows {
		out[i] = keyuse.Computer{Owner: kernel.OwnerID(c.OwnerID), MachineID: c.MachineID}
	}
	return out, wrap(err, "list computers with open requests for keys")
}

// CloseOpenKeyRequests closes the open requests of every account.
func (r *repo) CloseOpenKeyRequests(ctx context.Context, result string, at time.Time) error {
	_, err := r.q.CloseOpenKeyRequests(ctx, db.CloseOpenKeyRequestsParams{Result: result, ClosedAt: nullMS(&at)})
	return wrap(err, "close the open requests for keys")
}

// DeleteClosedKeyRequests deletes the requests of every account that were
// over before that moment. The query doesn't count them, so this does first,
// in the transaction it is called in.
func (r *repo) DeleteClosedKeyRequests(ctx context.Context, before time.Time) (n int, err error) {
	at := sql.NullInt64{Int64: ms(before), Valid: true}
	err = r.tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM key_requests WHERE state = 'closed' AND closed_at < $1`, at).Scan(&n)
	if err == nil && n > 0 {
		err = r.q.DeleteClosedKeyRequests(ctx, at)
	}
	if err != nil {
		return 0, wrap(err, "delete old requests for keys")
	}
	return n, nil
}
