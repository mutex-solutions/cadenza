package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// These tests are of two starts on one PostgreSQL database: a server that was
// killed may leave a transaction that PostgreSQL still finishes, and the next
// start meets it. No clock and no luck: the other start's transaction is the
// test's own, and it ends once PostgreSQL says that the migration waits for it.

func TestAStartWaitsForAStepAnotherStartIsAboutToKeep(t *testing.T) {
	onPostgres(t, "cadenza_steps_together_test", func(t *testing.T, d *sql.DB) {
		ms, err := migrations(schemaFS, "postgres")
		if err != nil {
			t.Fatal(err)
		}
		if err := MigrateTo(t.Context(), d, "postgres", 0); err != nil {
			t.Fatal(err)
		}
		for _, m := range ms {
			other := begin(t, d)
			if err := run(t.Context(), other.Tx, "postgres", m); err != nil {
				t.Fatal(err)
			}
			other.exec(`INSERT INTO schema_migrations (version) VALUES ($1)`, m.version)
			if err := other.keepOnceWaitedFor(func() error { return MigrateTo(t.Context(), d, "postgres", m.version) }); err != nil {
				t.Errorf("the start that waited for %s: %v", m.name, err)
			}
			if err := MigrateTo(t.Context(), d, "postgres", m.version); err != nil {
				t.Fatalf("the start after that, at %s: %v", m.name, err)
			}
		}
	})
}

func TestAStartWaitsBeforeTakingItsRepeatableReadSnapshot(t *testing.T) {
	onPostgres(t, "cadenza_steps_snapshot_test", func(t *testing.T, d *sql.DB) {
		if err := MigrateTo(t.Context(), d, "postgres", 2); err != nil {
			t.Fatal(err)
		}
		d.SetMaxOpenConns(2) // the older transaction and the session set below
		other := begin(t, d)
		other.exec(stepFile(t, 3))
		other.exec(`INSERT INTO schema_migrations (version) VALUES (3)`)
		exec(t, d, "postgres", `SET default_transaction_isolation = 'repeatable read'`)
		if err := other.keepOnceWaitedFor(func() error { return MigrateTo(t.Context(), d, "postgres", 3) }); err != nil {
			t.Errorf("the start that waited: %v", err)
		}
	})
}

func TestAStartWaitsForAnotherThatRenewsTheMentionTriggers(t *testing.T) {
	onPostgres(t, "cadenza_mention_together_test", func(t *testing.T, d *sql.DB) {
		if err := MigrateTo(t.Context(), d, "postgres", mentionRules-1); err != nil {
			t.Fatal(err)
		}
		first, err := os.ReadFile("testdata/0074_first_postgres.sql")
		if err != nil {
			t.Fatal(err)
		}
		exec(t, d, "postgres", string(first))
		exec(t, d, "postgres", `INSERT INTO schema_migrations (version) VALUES (74)`)
		other := begin(t, d)
		other.exec(`LOCK TABLE schema_migrations IN SHARE ROW EXCLUSIVE MODE`)
		other.exec(firstMentionRules["postgres"].drop)
		if err := other.keepOnceWaitedFor(func() error { return MigrateTo(t.Context(), d, "postgres", mentionRules) }); err != nil {
			t.Errorf("the start that waited: %v", err)
		}
	})
}

func TestTwoStartsOnAnEmptyDatabase(t *testing.T) {
	onPostgres(t, "cadenza_empty_together_test", func(t *testing.T, d *sql.DB) {
		other := begin(t, d)
		other.exec(`CREATE TABLE schema_migrations (version BIGINT PRIMARY KEY)`)
		if err := other.keepOnceWaitedFor(func() error { return MigrateTo(t.Context(), d, "postgres", 3) }); err != nil {
			t.Errorf("the start that waited: %v", err)
		}
		if err := MigrateTo(t.Context(), d, "postgres", 3); err != nil {
			t.Errorf("the start after that: %v", err)
		}
	})
}

func TestAStartGivesUpOnATransactionNobodyEnds(t *testing.T) {
	onPostgres(t, "cadenza_forgotten_test", func(t *testing.T, d *sql.DB) {
		// A start that waits longer than its own limit, or without one, runs
		// into this context instead of refusing.
		start := func() error {
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			return migrateTo(ctx, d, "postgres", 3, 50*time.Millisecond)
		}
		refused := func(forgotten otherStart, says ...string) {
			t.Helper()
			err := start()
			if !kernel.Is(err, kernel.KindConflict) {
				t.Errorf("got %v, want a conflict", err)
				err = errors.New("")
			}
			for _, want := range append(says, "for more than 50ms", "then start cadenza-server again") {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("%q doesn't say %q", err, want)
				}
			}
			if err := forgotten.Rollback(); err != nil {
				t.Fatal(err)
			}
		}
		names := func(o otherStart) []string {
			return []string{"state idle in transaction for ", fmt.Sprintf("SELECT pg_terminate_backend(%d)", o.pid)}
		}
		empty := begin(t, d)
		empty.exec(`CREATE TABLE schema_migrations (version BIGINT PRIMARY KEY)`)
		refused(empty)
		if err := MigrateTo(t.Context(), d, "postgres", 2); err != nil {
			t.Fatal(err)
		}
		step := begin(t, d)
		step.exec(`INSERT INTO schema_migrations (version) VALUES (3)`)
		refused(step, names(step)...)
		exclusive := begin(t, d)
		exclusive.exec(`LOCK TABLE schema_migrations IN ACCESS EXCLUSIVE MODE`)
		refused(exclusive, names(exclusive)...)
		if err := start(); err != nil {
			t.Errorf("once that transaction is over: %v", err)
		}
		// Nothing is left to do, and reading that has the same limit.
		exclusive = begin(t, d)
		exclusive.exec(`LOCK TABLE schema_migrations IN ACCESS EXCLUSIVE MODE`)
		refused(exclusive, names(exclusive)...)
	})
}

// The wait has the start's limit, the step itself the one the connection came
// with, and a server that reads the table isn't kept waiting.
func TestAStepLeavesReadersAndItsOwnLocksAlone(t *testing.T) {
	onPostgres(t, "cadenza_step_lock_test", func(t *testing.T, d *sql.DB) {
		if err := MigrateTo(t.Context(), d, "postgres", 2); err != nil {
			t.Fatal(err)
		}
		reader := begin(t, d)
		reader.exec(`SET LOCAL lock_timeout = 50`)
		d.SetMaxOpenConns(2) // the reader's connection and one for the step
		limit := func(q rowQuerier) (is string) {
			t.Helper()
			if err := q.QueryRowContext(t.Context(), `SHOW lock_timeout`).Scan(&is); err != nil {
				t.Fatal(err)
			}
			return is
		}
		for _, own := range []string{"0", "7s", "1234ms"} {
			exec(t, d, "postgres", `SET lock_timeout = '`+own+`'`)
			var first, inStep string
			err := waiting(t.Context(), d, 90*time.Second, func(tx *sql.Tx) error {
				first = limit(tx)
				return nil
			}, func(tx *sql.Tx) error {
				inStep = limit(tx)
				return nil
			})
			if err != nil || first != "90s" || inStep != own || limit(d) != own {
				t.Errorf("lock_timeout is %q while waiting, %q in the step and %q after it, want 90s and twice %q (%v)", first, inStep, limit(d), own, err)
			}
		}
		if err := alone(t.Context(), d, "postgres", stepWait, func(*sql.Tx) error {
			reader.exec(`SELECT version FROM schema_migrations`)
			return nil
		}); err != nil {
			t.Error(err)
		}
	})
}

// An older server takes no lock before its step, so it may keep the step while
// this start already waits for the step's tables with the lock on the list.
func TestAStartGoesOnAfterADeadlockWithAnOlderOne(t *testing.T) {
	onPostgres(t, "cadenza_deadlock_test", func(t *testing.T, d *sql.DB) {
		if err := MigrateTo(t.Context(), d, "postgres", 2); err != nil {
			t.Fatal(err)
		}
		older := begin(t, d)
		older.exec(`SET LOCAL deadlock_timeout = '10min'`) // so PostgreSQL ends the start, never this one
		older.exec(stepFile(t, 3))
		kept := make(chan error, 1)
		tries := 0
		goSteps["thread_counts.sql"] = func(ctx context.Context, tx *sql.Tx, _ string) error {
			if tries++; tries > 1 {
				return nil
			}
			go func() {
				_, err := older.Exec(`INSERT INTO schema_migrations (version) VALUES (3)`)
				if err == nil {
					err = older.Commit()
				}
				kept <- err
			}()
			for waits := false; !waits; {
				if err := tx.QueryRowContext(ctx, `SELECT pg_backend_pid() = ANY (pg_blocking_pids($1))`, older.pid).Scan(&waits); err != nil {
					return err
				}
			}
			return nil
		}
		t.Cleanup(func() { delete(goSteps, "thread_counts.sql") })
		if err := MigrateTo(t.Context(), d, "postgres", 3); err != nil {
			t.Errorf("the start that met the older one: %v", err)
		}
		if err := <-kept; err != nil {
			t.Errorf("the older one: %v", err)
		}
		if tries != 1 {
			t.Errorf("the step was begun %d times, want once: the older start has kept it", tries)
		}
	})
}

// A step is tried again once, and only after a deadlock.
func TestAStepIsTriedAgainOnceAfterADeadlock(t *testing.T) {
	for _, c := range []struct {
		name, code  string
		fails, want int
		ok          bool
	}{
		{"one deadlock", pgDeadlock, 1, 2, true},
		{"a deadlock again", pgDeadlock, 2, 2, false},
		{"another error", pgSerialization, 1, 1, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			onPostgres(t, "cadenza_deadlock_again_test", func(t *testing.T, d *sql.DB) {
				if err := MigrateTo(t.Context(), d, "postgres", 2); err != nil {
					t.Fatal(err)
				}
				// A sequence counts on when a transaction is rolled back.
				exec(t, d, "postgres", `CREATE SEQUENCE tries`)
				exec(t, d, "postgres", fmt.Sprintf(`CREATE FUNCTION fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
  IF nextval('tries') <= %d THEN RAISE EXCEPTION 'stopped' USING ERRCODE = '%s'; END IF; RETURN NEW; END $$`, c.fails, c.code))
				exec(t, d, "postgres", `CREATE TRIGGER fail BEFORE INSERT ON schema_migrations FOR EACH ROW EXECUTE FUNCTION fail()`)
				err := MigrateTo(t.Context(), d, "postgres", 3)
				if (err == nil) != c.ok || !c.ok && sqlState(err) != c.code {
					t.Errorf("the start ended with %v", err)
				}
				var tries int
				if err := d.QueryRow(`SELECT last_value FROM tries`).Scan(&tries); err != nil || tries != c.want {
					t.Errorf("%d tries, want %d (%v)", tries, c.want, err)
				}
			})
		})
	}
}

func stepFile(t *testing.T, version int64) string {
	t.Helper()
	ms, err := migrations(schemaFS, "postgres")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ms {
		if m.version == version {
			return string(m.body)
		}
	}
	t.Fatalf("no step %d", version)
	return ""
}

func onPostgres(t *testing.T, schema string, fn func(t *testing.T, d *sql.DB)) {
	t.Helper()
	eachEngine(t, schema, func(t *testing.T, d *sql.DB, engine string) {
		if engine != "postgres" {
			t.Skip("one process at a time has a SQLite database open")
		}
		d.SetMaxOpenConns(4)
		fn(t, d)
	})
}

// otherStart is the transaction of another start.
type otherStart struct {
	*sql.Tx
	t   *testing.T
	pid int
}

func begin(t *testing.T, d *sql.DB) otherStart {
	t.Helper()
	tx, err := d.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	o := otherStart{Tx: tx, t: t}
	if err := tx.QueryRow(`SELECT pg_backend_pid()`).Scan(&o.pid); err != nil {
		t.Fatal(err)
	}
	return o
}

func (o otherStart) exec(q string, args ...any) {
	o.t.Helper()
	if _, err := o.Exec(q, args...); err != nil {
		o.t.Fatal(err)
	}
}

// keepOnceWaitedFor runs start, commits once PostgreSQL says that a session
// waits for this transaction, and returns how start ended.
func (o otherStart) keepOnceWaitedFor(start func() error) error {
	o.t.Helper()
	ended := make(chan error, 1)
	go func() { ended <- start() }()
	for waits := false; !waits; {
		select {
		case err := <-ended:
			o.t.Fatalf("the start ended (%v) and never waited for the other one", err)
		default:
		}
		if err := o.QueryRow(`SELECT EXISTS (SELECT 1 FROM pg_locks WHERE NOT granted AND $1 = ANY (pg_blocking_pids(pid)))`, o.pid).Scan(&waits); err != nil {
			o.t.Fatal(err)
		}
	}
	if err := o.Commit(); err != nil {
		o.t.Fatal(err)
	}
	return <-ended
}
