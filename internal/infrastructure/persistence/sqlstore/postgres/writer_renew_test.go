package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

type fakeWriterConn struct {
	mu     sync.Mutex
	closed bool
	ping   func(context.Context) error
}

func (c *fakeWriterConn) PingContext(ctx context.Context) error {
	if c.ping != nil {
		return c.ping(ctx)
	}
	return nil
}

func (c *fakeWriterConn) ExecContext(context.Context, string, ...any) (sql.Result, error) {
	return nil, nil
}

func (c *fakeWriterConn) Close() error {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	return nil
}

func (c *fakeWriterConn) PID() int32 { return 0 }

func (c *fakeWriterConn) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

func liveWriterClaim(old *fakeWriterConn, reconnect func(context.Context) (heldConn, error)) (*writerClaim, *int) {
	pauses := 0
	c := &writerClaim{
		conn: old, timeout: 10 * time.Millisecond, attempts: 3, pause: 0,
		ping:      func(ctx context.Context, conn heldConn) error { return conn.PingContext(ctx) },
		reconnect: reconnect,
		wait: func(context.Context, time.Duration) error {
			pauses++
			return nil
		},
	}
	return c, &pauses
}

// A ping that stalls for the whole check timeout must not use up the
// reconnect's time: the reconnect gets a fresh timeout and succeeds.
func TestWriterRenewReconnectsAfterStalledPing(t *testing.T) {
	old := &fakeWriterConn{ping: func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}}
	fresh := &fakeWriterConn{}
	c, _ := liveWriterClaim(old, func(ctx context.Context) (heldConn, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) <= 0 {
			return nil, errors.New("reconnect context has no time left")
		}
		return fresh, nil
	})
	if err := c.renew(context.Background()); err != nil {
		t.Fatalf("renew after a stalled ping: %v", err)
	}
	if !old.isClosed() {
		t.Fatal("the stalled connection must be closed")
	}
	if c.conn != fresh {
		t.Fatal("the claim did not take the reconnected connection")
	}
}

// Transient reconnect failures are retried before the lock is presumed lost.
func TestWriterRenewRetriesTransientReconnectFailures(t *testing.T) {
	old := &fakeWriterConn{ping: func(context.Context) error { return errors.New("connection reset") }}
	fresh := &fakeWriterConn{}
	attempts := 0
	c, pauses := liveWriterClaim(old, func(ctx context.Context) (heldConn, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		attempts++
		if attempts < 3 {
			return nil, kernel.Unavailable("postgres is starting")
		}
		return fresh, nil
	})
	if err := c.renew(context.Background()); err != nil {
		t.Fatalf("renew with transient failures: %v", err)
	}
	if attempts != 3 || *pauses != 2 {
		t.Fatalf("reconnect tried %d times with %d pauses, want 3 and 2", attempts, *pauses)
	}
	if c.conn != fresh {
		t.Fatal("the claim did not take the reconnected connection")
	}
}

// Only a reconnect that still fails after the retries reports a loss.
func TestWriterRenewReportsLossOnlyAfterRetriesFail(t *testing.T) {
	old := &fakeWriterConn{ping: func(context.Context) error { return errors.New("connection reset") }}
	attempts := 0
	c, _ := liveWriterClaim(old, func(context.Context) (heldConn, error) {
		attempts++
		return nil, kernel.Unavailable("postgres is down")
	})
	err := c.renew(context.Background())
	if err == nil || !strings.Contains(err.Error(), "lost the database writer lock") || !strings.Contains(err.Error(), "postgres is down") {
		t.Fatalf("renew error = %v", err)
	}
	if attempts != 3 {
		t.Fatalf("reconnect tried %d times, want 3", attempts)
	}
	if c.conn != nil {
		t.Fatal("a lost claim must not keep a connection")
	}
	if !old.isClosed() {
		t.Fatal("the dropped connection must be closed")
	}
}

// Another server holding the lock is a definite loss: no retries.
func TestWriterRenewReportsLossWhenAnotherWriterHasTheLock(t *testing.T) {
	old := &fakeWriterConn{ping: func(context.Context) error { return errors.New("connection reset") }}
	attempts := 0
	c, pauses := liveWriterClaim(old, func(context.Context) (heldConn, error) {
		attempts++
		return nil, sqlstore.OtherWriterError()
	})
	err := c.renew(context.Background())
	if err == nil || !strings.Contains(err.Error(), "only one may run at a time") {
		t.Fatalf("renew error = %v", err)
	}
	if attempts != 1 || *pauses != 0 {
		t.Fatalf("reconnect tried %d times with %d pauses, want 1 and 0", attempts, *pauses)
	}
}
