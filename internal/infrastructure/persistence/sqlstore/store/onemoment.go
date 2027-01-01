package store

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// inRead runs fn's reads on the database as it is at one moment. It holds up
// no write, and its repo can make none.
func (s *Store) inRead(ctx context.Context, fn func(*repo) error) error {
	return s.p.ReadSnapshot(ctx, s.dialect, func(q sqlstore.Querier) error {
		conn, ok := q.(db.DBTX)
		if !ok {
			return kernel.Internal(nil, "read at one moment")
		}
		return fn(&repo{vault: s.vault, dialect: s.dialect, q: s.queries(conn), read: q})
	})
}

func (a accessStore) InRead(ctx context.Context, fn func(access.Repo) error) error {
	return a.s.inRead(ctx, func(r *repo) error { return fn(r) })
}

func (a sharingStore) InRead(ctx context.Context, fn func(sharing.Repo) error) error {
	return a.s.inRead(ctx, func(r *repo) error { return fn(r) })
}
