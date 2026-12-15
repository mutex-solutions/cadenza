package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// writerLockKey is the session advisory lock held by the one server writing
// to a database ("cadenza" in ASCII).
const writerLockKey int64 = 0x63616465_6e7a61

// ClaimWriter makes this process the database's only writer, and checks that
// event numbers come out in the order they are handed out. Both are what
// eventlog.Bus relies on. It holds an advisory lock on a dedicated connection
// until release is called (on shutdown); a second server gets OtherWriterError.
func (s *Store) ClaimWriter(ctx context.Context) (release func() error, err error) {
	if err := s.checkEventSequence(ctx); err != nil {
		return nil, err
	}
	conn, err := s.p.Write.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("claim database: %w", err)
	}
	var got bool
	if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", writerLockKey).Scan(&got); err != nil {
		return nil, errors.Join(fmt.Errorf("claim database: %w", err), conn.Close())
	}
	if !got {
		return nil, errors.Join(sqlstore.OtherWriterError(), conn.Close())
	}
	return func() error {
		// release runs on shutdown, after ctx may have been cancelled.
		_, err := conn.ExecContext(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", writerLockKey)
		return errors.Join(err, conn.Close())
	}, nil
}

// checkEventSequence refuses a sequence that caches numbers per connection:
// two connections would then hand out numbers out of order.
func (s *Store) checkEventSequence(ctx context.Context) error {
	var cache int64
	err := s.p.Write.QueryRowContext(ctx,
		"SELECT seqcache FROM pg_sequence WHERE seqrelid = pg_get_serial_sequence('events', 'seq')::regclass").Scan(&cache)
	if err != nil {
		return fmt.Errorf("check the events sequence: %w", err)
	}
	if cache != 1 {
		return kernel.Conflict("the events sequence caches %d numbers per connection; Cadenza needs 1 to keep live changes in order", cache).
			WithFix("run: ALTER TABLE events ALTER COLUMN seq SET CACHE 1")
	}
	return nil
}
