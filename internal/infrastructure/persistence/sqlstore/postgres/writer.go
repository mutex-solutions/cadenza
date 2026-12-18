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
	// writerCheckTimeout bounds one check, reconnect attempt or unlock.
	writerCheckTimeout = 5 * time.Second
	// writerReconnectAttempts is how many times a dropped connection is
	// reconnected before the lock counts as lost. A database that stalls for
	// one check must not stop the server when it is reachable again.
	writerReconnectAttempts = 3
	// writerReconnectPause is the wait between reconnect attempts.
	writerReconnectPause = time.Second
	// writerIdleTimeout is idle_session_timeout on the lock connection once
	// the monitor pings it every writerCheckEvery: Postgres then ends the
	// session of a server that stopped pinging, whatever the network between
	// them still reports, and so releases its lock. It is four checks long so
	// a live server never reaches it. Only the monitored lock connection gets
	// it: pooled connections and a restore's lock sit idle legitimately.
	writerIdleTimeout = 4 * writerCheckEvery
	// staleSessionWait bounds waiting for Postgres to end this server's own
	// earlier lock session.
	staleSessionWait = 3 * time.Second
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
	if s.writerFence == nil {
		s.writerFence = &writerFence{}
	}
	var conn heldConn
	if f, ok := s.writerFence.(*openWriterFence); ok {
		conn = f.takeOpen()
	}
	if conn == nil {
		conn, err = s.takeWriterConn(ctx)
		if err != nil {
			return nil, fmt.Errorf("claim database: %w", err)
		}
	}
	if err := armIdleTimeout(ctx, conn); err != nil {
		return nil, fmt.Errorf("claim database: %w", errors.Join(err, conn.Close()))
	}
	s.writerFence.Claim(conn.PID())
	monitorCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	c := &writerClaim{
		cancel: cancel, conn: conn, every: every, wake: wake, fence: s.writerFence,
		lost: make(chan error, 1), done: make(chan struct{}),
		timeout: writerCheckTimeout, attempts: writerReconnectAttempts, pause: writerReconnectPause,
		ping: func(ctx context.Context, conn heldConn) error { return conn.PingContext(ctx) },
		reconnect: func(ctx context.Context) (heldConn, error) {
			conn, err := s.takeWriterConn(ctx)
			if err != nil {
				return nil, err
			}
			if err := armIdleTimeout(ctx, conn); err != nil {
				return nil, errors.Join(err, conn.Close())
			}
			return conn, nil
		},
		endStale: s.endStaleSession,
		wait:     sleepContext,
	}
	s.writerLost = c.lost
	go c.watch(monitorCtx)
	return c.release, nil
}

// takeWriterConn opens a connection and tries to take the writer lock on it.
// When another session holds it, the error names that session.
func (s *Store) takeWriterConn(ctx context.Context) (heldConn, error) {
	conn, err := s.p.Write.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	var got bool
	if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", writerLockKey).Scan(&got); err != nil {
		return nil, errors.Join(fmt.Errorf("take the writer lock: %w", err), conn.Close())
	}
	if !got {
		return nil, errors.Join(heldByError(ctx, conn), conn.Close())
	}
	var pid int32
	var started time.Time
	if err := conn.QueryRowContext(ctx, "SELECT pid, backend_start FROM pg_stat_activity WHERE pid = pg_backend_pid()").
		Scan(&pid, &started); err != nil {
		return nil, errors.Join(fmt.Errorf("read the writer connection's backend pid: %w", err), conn.Close())
	}
	return &lockConn{Conn: conn, pid: pid, started: started}, nil
}

// armIdleTimeout sets writerIdleTimeout on the monitored lock connection.
func armIdleTimeout(ctx context.Context, conn heldConn) error {
	if _, err := conn.ExecContext(ctx, fmt.Sprintf("SET idle_session_timeout = %d", writerIdleTimeout.Milliseconds())); err != nil {
		return fmt.Errorf("set the writer connection's idle timeout: %w", err)
	}
	return nil
}

// endStaleSession ends this server's own earlier lock session, named by its
// backend pid and start time, when Postgres still keeps it after the
// connection broke on this side (a NAT or load balancer dropped the flow
// without telling the database). The start time makes sure it is that very
// session and not a later one that reused the pid, so no other server's lock
// is ever taken away. It reports whether the session ended.
func (s *Store) endStaleSession(ctx context.Context, old heldConn) (bool, error) {
	if old.PID() == 0 || old.Started().IsZero() {
		return false, nil
	}
	var ended bool
	err := s.p.Write.QueryRowContext(ctx, `SELECT coalesce(bool_or(pg_terminate_backend(pid, $3)), false)
FROM pg_stat_activity WHERE pid = $1 AND backend_start = $2`, old.PID(), old.Started(), staleSessionWait.Milliseconds()).Scan(&ended)
	if err != nil {
		return false, fmt.Errorf("end this server's earlier writer session (backend pid %d): %w", old.PID(), err)
	}
	return ended, nil
}

// lockConn is the dedicated connection holding the advisory lock, with the
// backend PID that pg_locks names as its holder and when that backend started.
type lockConn struct {
	*sql.Conn
	pid     int32
	started time.Time
}

func (c *lockConn) PID() int32 { return c.pid }

func (c *lockConn) Started() time.Time { return c.started }

// heldConn is the dedicated connection holding the advisory lock.
type heldConn interface {
	PingContext(context.Context) error
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	Close() error
	PID() int32
	// Started is when the backend started (pg_stat_activity.backend_start);
	// with the PID it names exactly one session.
	Started() time.Time
}

// writerClaim is one held writer lock and the goroutine watching its
// connection.
type writerClaim struct {
	cancel    context.CancelFunc
	every     time.Duration
	wake      <-chan time.Time
	lost      chan error
	done      chan struct{}
	timeout   time.Duration
	attempts  int
	pause     time.Duration
	ping      func(context.Context, heldConn) error
	reconnect func(context.Context) (heldConn, error)
	// endStale ends this server's own dropped lock session that Postgres
	// still keeps; nil never tries.
	endStale func(context.Context, heldConn) (bool, error)
	wait     func(context.Context, time.Duration) error
	fence    sqlstore.WriterFence

	mu         sync.Mutex
	conn       heldConn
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

// renew checks the held connection; if it dropped, it closes it and
// reconnects to take the lock again, or reports the loss. Each reconnect
// attempt gets its own timeout so a ping that spent the whole check budget
// does not leave no time to reacquire the lock. When the lock turns out held,
// the holder may be the dropped session itself, which Postgres has not
// noticed is gone: that one session is ended once and the lock taken again.
// Only another session holding the lock or every attempt failing counts as
// a loss; the loss names the ping failure that started it.
func (c *writerClaim) renew(parent context.Context) error {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return nil
	}
	pingCtx, cancelPing := context.WithTimeout(parent, c.timeout)
	pingErr := c.ping(pingCtx, conn)
	cancelPing()
	if pingErr == nil {
		return nil
	}
	if parent.Err() != nil {
		return parent.Err()
	}
	if c.fence != nil {
		c.fence.Unconfirmed()
	}
	c.mu.Lock()
	if c.conn == conn {
		c.conn = nil
	}
	c.mu.Unlock()
	closeErr := conn.Close()
	stopped, retakeErr := c.retake(parent, conn)
	if retakeErr == nil || stopped {
		return retakeErr
	}
	return fmt.Errorf("lost the database writer lock after its connection (backend pid %d) failed a check (%w): %w",
		conn.PID(), pingErr, errors.Join(closeErr, retakeErr))
}

// retake reconnects and takes the lock again after old dropped. stopped is
// true when the error is only that parent ended.
func (c *writerClaim) retake(parent context.Context, old heldConn) (stopped bool, err error) {
	var reconnectErr error
	endedStale := false
	for attempt := 0; attempt < c.attempts; attempt++ {
		if attempt > 0 {
			if err := c.wait(parent, c.pause); err != nil {
				return true, err
			}
		}
		ctx, cancel := context.WithTimeout(parent, c.timeout)
		newConn, err := c.reconnect(ctx)
		cancel()
		if err == nil {
			return parent.Err() != nil, c.adopt(parent, newConn)
		}
		if parent.Err() != nil {
			return true, parent.Err()
		}
		reconnectErr = err
		if !kernel.Is(err, kernel.KindConflict) {
			continue
		}
		if endedStale || c.endStale == nil {
			break // another session holds the lock; retrying cannot win it
		}
		endedStale = true
		ended, endErr := c.endStaleWithin(parent, old)
		if endErr != nil {
			reconnectErr = errors.Join(reconnectErr, endErr)
		}
		if !ended {
			break // not this server's old session: another server holds the lock
		}
		attempt-- // meeting this server's own old session does not use up an attempt
	}
	return false, reconnectErr
}

// adopt makes conn the held connection, unless the claim is being released.
func (c *writerClaim) adopt(parent context.Context, conn heldConn) error {
	c.mu.Lock()
	if parent.Err() != nil {
		c.mu.Unlock()
		return errors.Join(conn.Close(), parent.Err())
	}
	c.conn = conn
	c.mu.Unlock()
	if c.fence != nil {
		c.fence.Claim(conn.PID())
	}
	return nil
}

// endStaleWithin is endStale with the check timeout.
func (c *writerClaim) endStaleWithin(parent context.Context, old heldConn) (bool, error) {
	ctx, cancel := context.WithTimeout(parent, c.timeout)
	defer cancel()
	return c.endStale(ctx, old)
}

// sleepContext waits for d or until ctx ends.
func sleepContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// release stops the watch, unlocks the held connection and closes it.
func (c *writerClaim) release() error {
	c.once.Do(func() {
		c.cancel()
		<-c.done
		if c.fence != nil {
			c.fence.Unconfirmed()
		}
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
