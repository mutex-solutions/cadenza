package postgres

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
)

func openStore(t *testing.T) storetest.Store { return openEmpty(t) }

// meets are the two ways an end can come before a change: it is committed, or
// it holds its locks and the change waits for it.
var meets = map[string]storetest.Meet{"committed": storetest.EndFirst, "under way": endUnderWay}

// endUnderWay starts the end and holds it at the first row it changes, past its
// locks, until the change waits too.
func endUnderWay(t *testing.T, st storetest.Store, end func() error) func() error {
	ctx, s := context.Background(), st.(*Store)
	tx, err := s.p.Write.BeginTx(ctx, nil)
	must(t, err)
	for _, table := range []string{"accounts", "agent_sessions", "machines"} {
		_, err = tx.ExecContext(ctx, "SELECT 1 FROM "+table+" FOR UPDATE") //nolint:gosec // one of the names above
		must(t, err)
	}
	ended := make(chan error, 1)
	go func() { ended <- end() }()
	waitForWaiting(t, s, 1)
	go func() {
		waitForWaiting(t, s, 2)
		if err := tx.Rollback(); err != nil {
			t.Error(err)
		}
	}()
	return func() error { return <-ended }
}

// waitForWaiting returns once n transactions wait for a lock.
func waitForWaiting(t *testing.T, s *Store, n int) {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var got int
		if err := s.p.Read.QueryRowContext(context.Background(),
			`SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&got); err != nil {
			t.Error(err)
			return
		}
		if got >= n {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Errorf("%d transactions never waited at once", n)
}

func TestWritesOfAnEndedAccount(t *testing.T) {
	for name, meet := range meets {
		t.Run(name, func(t *testing.T) { storetest.WritesOfAnEndedAccount(t, openStore, meet) })
	}
}

func TestPostsOfAnEndedSession(t *testing.T) {
	for name, meet := range meets {
		t.Run(name, func(t *testing.T) { storetest.PostsOfAnEndedSession(t, openStore, meet) })
	}
}

func TestAcksOfAnEndedSession(t *testing.T) {
	for name, meet := range meets {
		t.Run(name, func(t *testing.T) { storetest.AcksOfAnEndedSession(t, openStore, meet) })
	}
}

// endDuring starts the end inside a change that isn't committed and says
// whether it waits for it.
func endDuring(t *testing.T, st storetest.Store, end func() error) (waited bool, ended func() error) {
	done := make(chan error, 1)
	go func() { done <- end() }()
	return waitsForLock(t, st.(*Store), done), func() error { return <-done }
}

// waitsForLock is true once a transaction waits for a lock, false when done
// has an answer before.
func waitsForLock(t *testing.T, s *Store, done chan error) bool {
	for range 5000 {
		var n int
		if err := s.p.Read.QueryRowContext(context.Background(),
			`SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&n); err != nil {
			t.Error(err)
			return false
		}
		if n > 0 {
			return true
		}
		select {
		case err := <-done:
			done <- err
			return false
		case <-time.After(2 * time.Millisecond):
		}
	}
	t.Error("it neither ended nor waited")
	return false
}

func TestAdminsWhoseRoleEnds(t *testing.T) { storetest.AdminsWhoseRoleEnds(t, openStore, endDuring) }

// An admin who deletes an account stays one until it is gone.
func TestAnAdminsRoleEndsAfterTheirDeletion(t *testing.T) {
	storetest.DeletionOfAnEndedAdmin(t, openStore(t), func(end func() error, s storetest.Store, remove func() error) (bool, error, error) {
		ctx, st := context.Background(), s.(*Store)
		tx, err := st.p.Write.BeginTx(ctx, nil)
		must(t, err)
		_, err = tx.ExecContext(ctx, "SELECT 1 FROM accounts WHERE id = 'o_member' FOR UPDATE")
		must(t, err)
		removed, ended := make(chan error, 1), make(chan error, 1)
		go func() { removed <- remove() }()
		waitForWaiting(t, st, 1)
		go func() { ended <- end() }()
		waited := true
		for range 5000 { // the deletion waits for the row; does the end wait too?
			var n int
			must(t, st.p.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&n))
			if n > 1 {
				break
			}
			if len(ended) > 0 {
				waited = false
				break
			}
			time.Sleep(2 * time.Millisecond)
		}
		must(t, tx.Rollback())
		return waited, <-removed, <-ended
	})
}

// The changes of any pair take their locks in one order: PostgreSQL never has
// to end one of them.
func TestAllPairsOfChanges(t *testing.T) {
	s := openEmpty(t)
	deadlocks := func() (n int) {
		must(t, s.p.Write.QueryRowContext(t.Context(), `SELECT deadlocks FROM pg_stat_database WHERE datname = current_database()`).Scan(&n))
		return n
	}
	before := deadlocks()
	storetest.AllPairs(t, s, 8, 10)
	must(t, s.p.Write.Close()) // each connection reports its count when it ends
	db, err := sql.Open("pgx", os.Getenv("CADENZA_TEST_POSTGRES"))
	must(t, err)
	defer db.Close()
	var after int
	must(t, db.QueryRow(`SELECT deadlocks FROM pg_stat_database WHERE datname = current_database()`).Scan(&after))
	if after != before {
		t.Errorf("PostgreSQL ended %d transactions for a deadlock", after-before)
	}
}
