package postgres

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

// A start under way and the end of its sign-in take the computer's lock, so
// the one waits for the other. SQLite runs one writer transaction at a time.
func TestASignOutWaitsForAStartUnderWay(t *testing.T) {
	s := openTest(t)
	storetest.StartDuringSignOut(t, s, func(over <-chan struct{}) {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		for {
			var n int
			must(t, s.p.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&n))
			if n > 0 {
				return
			}
			select {
			case <-over:
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
	})
}

// Signing out looks only at the account's own requests and devices.
func TestSigningOutFindsKeysByTheirAccount(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	openForTest(t, url)
	values := strings.NewReplacer("$1", "'1'", "$2", "'o'")
	for name, q := range map[string]string{
		"closing": values.Replace(store.CloseGivenSQL([]string{"'d_1'", "'d_2'"})),
		"locking": values.Replace(store.LockGivenSQL),
	} {
		got := planWithoutScans(t, url, q)
		// key_runs is empty here, and PostgreSQL may read it whole then.
		whole := strings.Contains(got, "Seq Scan on key_requests") || strings.Contains(got, "Seq Scan on signin_devices")
		if whole || !strings.Contains(got, "key_requests_") {
			t.Errorf("%s:\n%s", name, got)
		}
		t.Logf("%s:\n%s", name, got)
	}
}
