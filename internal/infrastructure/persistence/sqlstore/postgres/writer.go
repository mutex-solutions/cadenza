package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// writerLockKey is the session advisory lock held by the one server writing
// to a database ("cadenza" in ASCII).
const writerLockKey int64 = 0x63616465_6e7a61

const (
	// writerCheckEvery is how often the held connection is checked while the
	// server runs.
	writerCheckEvery = 15 * time.Second
	// writerCheckTimeout bounds one check, reconnection or unlock.
	writerCheckTimeout = 5 * time.Second
)

// ClaimWriter makes this process the database's only writer, and checks that
// event numbers come out in the order they are handed out. Both are what
// eventlog.Bus relies on. It holds an advisory lock on a dedicated connection
// until release is called (on shutdown); a second server gets OtherWriterError.
// The connection is checked while the server runs: if it drops and the lock
// cannot be taken again because another server holds it, WriterLost delivers
// an error so the server stops.
func (s *Store) ClaimWriter(ctx context.Context) (release func() error, err error) {
	return s.claimWriter(ctx, writerCheckEvery, nil)
}

// WriterLost is the active claim's loss channel, or nil before a claim.
func (s *Store) WriterLost() <-chan error { return s.writerLost }

// claimWriter is ClaimWriter with its check interval and an optional wake
// channel, which lets tests drive a check without waiting for the ticker.
func (s *Store) claimWriter(ctx context.Context, every time.Duration, wake <-chan time.Time) (release func() error, err error) {
	if err := s.checkEventSequence(ctx); err != nil {
		return nil, err
	}
	conn, err := s.takeWriterConn(ctx)
	if err != nil {
		return nil, fmt.Errorf("claim database: %w", err)
	}
	monitorCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	c := &writerClaim{s: s, cancel: cancel, conn: conn, every: every, wake: wake,
		lost: make(chan error, 1), done: make(chan struct{})}
	s.writerLost = c.lost
	go c.watch(monitorCtx)
	return c.release, nil
}

// takeWriterConn opens a connection and tries to take the writer lock on it.
func (s *Store) takeWriterConn(ctx context.Context) (*sql.Conn, error) {
	conn, err := s.p.Write.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	var got bool
	if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", writerLockKey).Scan(&got); err != nil {
		return nil, errors.Join(fmt.Errorf("take the writer lock: %w", err), conn.Close())
	}
	if !got {
		return nil, errors.Join(sqlstore.OtherWriterError(), conn.Close())
	}
	return conn, nil
}

// writerClaim is one held writer lock and the goroutine watching its
// connection.
type writerClaim struct {
	s      *Store
	cancel context.CancelFunc
	every  time.Duration
	wake   <-chan time.Time
	lost   chan error
	done   chan struct{}

	mu         sync.Mutex
	conn       *sql.Conn
	once       sync.Once
	releaseErr error
}

// watch checks the held connection until ctx ends or a lost lock.
func (c *writerClaim) watch(ctx context.Context) {
	defer close(c.done)
	tick := time.NewTicker(c.every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-c.wake:
		}
		err := c.renew(ctx)
		if err == nil {
			continue
		}
		if ctx.Err() != nil {
			return
		}
		c.lost <- err
		return
	}
}

// renew checks the held connection; if it dropped, it reconnects and takes
// the lock again, or reports the loss.
func (c *writerClaim) renew(parent context.Context) error {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(parent, writerCheckTimeout)
	defer cancel()
	if err := conn.PingContext(ctx); err == nil {
		return nil
	}
	if parent.Err() != nil {
		return nil
	}
	c.mu.Lock()
	if c.conn == conn {
		c.conn = nil
	}
	c.mu.Unlock()
	closeErr := conn.Close()
	newConn, err := c.s.takeWriterConn(ctx)
	if err != nil {
		if parent.Err() != nil {
			return nil
		}
		return fmt.Errorf("lost the database writer lock: %w", errors.Join(closeErr, err))
	}
	c.mu.Lock()
	if parent.Err() != nil {
		c.mu.Unlock()
		return errors.Join(newConn.Close())
	}
	c.conn = newConn
	c.mu.Unlock()
	return nil
}

// release stops the watch, unlocks the held connection and closes it.
func (c *writerClaim) release() error {
	c.once.Do(func() {
		c.cancel()
		<-c.done
		c.mu.Lock()
		conn := c.conn
		c.conn = nil
		c.mu.Unlock()
		if conn == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), writerCheckTimeout)
		defer cancel()
		_, unlockErr := conn.ExecContext(ctx, "SELECT pg_advisory_unlock($1)", writerLockKey)
		c.releaseErr = errors.Join(unlockErr, conn.Close())
	})
	return c.releaseErr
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
