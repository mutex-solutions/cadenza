package postgres

import (
	"database/sql"
	"os"
	"testing"
	"time"
)

// Check out all ten before returning any. One goroutine is enough to
// reproduce the pool pressure of ten callers without relying on timing.
func TestBurstReusesPostgresConnections(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	s := openForTest(t, url)
	db := s.p.Read
	before := db.Stats().MaxIdleClosed
	var calls [10]*sql.Conn
	for i := range calls {
		c, err := db.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		calls[i] = c
	}
	for _, c := range calls {
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if lost := db.Stats().MaxIdleClosed - before; lost != 0 {
		t.Fatalf("next burst must reconnect %d of 10 callers", lost)
	}
}

type burstPolicy struct {
	slots  int
	expiry time.Duration
}

func (b *burstPolicy) SetMaxIdleConns(n int)              { b.slots = n }
func (b *burstPolicy) SetConnMaxIdleTime(d time.Duration) { b.expiry = d }

func TestBurstConnectionsExpireBeforeSettle(t *testing.T) {
	var pool burstPolicy
	configureBurst(&pool)
	if pool.slots != 10 || pool.expiry != 5*time.Second {
		t.Fatalf("got %d idle slots for %s, want 10 for 5s", pool.slots, pool.expiry)
	}
}
