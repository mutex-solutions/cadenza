package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"
)

// waitingWorld is a SQLite store with one older artifact, t_old, that search
// has not read. committed is called after each transaction of its fill, and
// refuse before its end.
type waitingWorld struct {
	t         *testing.T
	d         *sql.DB
	fill      *SearchFill
	committed func()
	refuse    func(*sql.Tx) error
}

func newWaitingWorld(t *testing.T) *waitingWorld {
	d, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	d.SetMaxOpenConns(1)
	if err := Migrate(t.Context(), d, "sqlite"); err != nil {
		t.Fatal(err)
	}
	w := &waitingWorld{t: t, d: d, committed: func() {}, refuse: func(*sql.Tx) error { return nil }}
	w.artifact("t_old")
	w.run(`INSERT INTO posts (id, owner_id, thread_id, seq, title, summary, summary_html, session_id, retry_id, created_at) VALUES ('p_old', 'o', 't_old', 1, 't', 'harbour', '', 's', 'r', 1)`)
	w.run(`DELETE FROM search_read`)
	w.fill = NewSearchFill(SQLite, 0, d, func(ctx context.Context, fn func(*sql.Tx) error) error {
		tx, err := d.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if err := errors.Join(fn(tx), w.refuse(tx)); err != nil {
			return errors.Join(err, tx.Rollback())
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		w.committed()
		return nil
	})
	return w
}

func (w *waitingWorld) run(stmt string) {
	w.t.Helper()
	exec(w.t, w.d, "sqlite", stmt)
}

// artifact stores one whose row waits.
func (w *waitingWorld) artifact(id string) {
	w.t.Helper()
	w.run(`INSERT INTO threads (id, owner_id, session_id, machine_id, title, status, next_seq, created_at, updated_at) VALUES ('` + id + `', 'o', 's', 'm', 'Work', 'active', 2, 1, 1)`)
}

// written stores one that has no text to read; only its row waits.
func (w *waitingWorld) written(id string) {
	w.t.Helper()
	w.artifact(id)
	w.run(`INSERT INTO search_read (thread_id) VALUES ('` + id + `')`)
}

func (w *waitingWorld) rename(id string) {
	w.t.Helper()
	w.run(`UPDATE threads SET title_words = title_words || 'a' WHERE id = '` + id + `'`)
}

func (w *waitingWorld) count(query string) int {
	w.t.Helper()
	var n int
	if err := w.d.QueryRowContext(w.t.Context(), query).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

func (w *waitingWorld) waits() int {
	w.t.Helper()
	return w.count(`SELECT count(*) FROM search_read WHERE thread_id LIKE 'waiting:%'`)
}

func (w *waitingWorld) oldIsRead() bool {
	w.t.Helper()
	return w.count(`SELECT count(*) FROM search_parts WHERE thread_id = 't_old' AND words = 'harbour'`) > 0
}

func (w *waitingWorld) catchUp() {
	w.t.Helper()
	if err := w.fill.CatchUp(w.t.Context(), slog.New(slog.DiscardHandler)); err != nil {
		w.t.Fatal(err)
	}
}

// Somebody renames an artifact after each step of the fill, so a row always
// waits. Older text is read all the same, there at the start or imported
// meanwhile.
func TestOlderTextMakesProgressDuringRenames(t *testing.T) {
	for name, imported := range map[string]bool{"there at the start": false, "imported meanwhile": true} {
		t.Run(name, func(t *testing.T) {
			w := newWaitingWorld(t)
			w.written("t_new")
			if imported {
				w.run(`INSERT INTO search_read (thread_id) VALUES ('t_old')`)
			}
			steps := 0
			w.committed = func() {
				steps++
				if imported && steps == 3 {
					w.run(`DELETE FROM search_read WHERE thread_id = 't_old'`)
					w.fill.Wake()
				}
				if w.oldIsRead() {
					return
				}
				if steps >= 100 {
					t.Fatalf("older text still missing after %d steps, with one rename after each", steps)
				}
				w.rename("t_new")
			}
			w.catchUp()
			if !w.oldIsRead() || w.waits() != 0 {
				t.Errorf("at the end the older text is read: %v, and %d rows wait", w.oldIsRead(), w.waits())
			}
		})
	}
}

// Reading goes on at its own pace while others write: it doesn't pause for
// their rows after each step.
func TestOlderArtifactsAreReadWhileOthersWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newWaitingWorld(t)
		for i := range 29 {
			w.artifact(fmt.Sprintf("t_%03d", i))
		}
		w.run(`DELETE FROM search_read`)
		unread := func() int { return w.count(`SELECT count(*) FROM threads t WHERE` + unread) }
		began, took := time.Now(), time.Duration(-1)
		w.committed = func() {
			if left := unread(); left > 0 {
				w.fill.Soon(t.Context())
			} else if took < 0 {
				took = time.Since(began)
			}
		}
		w.catchUp()
		if took < 0 || took > 2*time.Second {
			t.Errorf("the pauses of 30 steps took %v, want at most 2s", took)
		}
	})
}

// After many writes, artifacts that are not read have a turn before all the
// rows are written, and the rest of the rows needs no new write.
func TestManyWaitingRowsLeaveATurn(t *testing.T) {
	w := newWaitingWorld(t)
	for i := range 3 * waitingBatch {
		w.written(fmt.Sprintf("t_%03d", i))
	}
	left := -1
	w.committed = func() {
		if left < 0 && w.oldIsRead() {
			left = w.waits()
		}
	}
	w.catchUp()
	if left <= 0 {
		t.Errorf("%d rows waited when the older text was read, want some", left)
	}
	if n := w.waits(); n != 0 {
		t.Errorf("%d rows still wait at the end", n)
	}
}

// As many artifacts as one batch holds change all the time: the one after
// them has its row written too.
func TestBusyArtifactsLeaveOthersATurn(t *testing.T) {
	w := newWaitingWorld(t)
	w.run(`INSERT INTO search_read (thread_id) VALUES ('t_old')`)
	for i := range waitingBatch {
		w.written(fmt.Sprintf("t_%03d", i))
	}
	w.written("t_last")
	last := func() int { return w.count(`SELECT count(*) FROM search_read WHERE thread_id = 'waiting:t_last'`) }
	steps := 0
	w.committed = func() {
		steps++
		if last() == 0 {
			return
		}
		if steps >= 10*waitingBatch {
			t.Fatalf("the last artifact still waits after %d steps", steps)
		}
		for i := range waitingBatch {
			w.rename(fmt.Sprintf("t_%03d", i))
		}
	}
	w.catchUp()
	if n := w.waits(); n != 0 {
		t.Errorf("%d rows still wait at the end", n)
	}
}

// A row that can't be written doesn't keep the others, or older text, from
// their turn when the fill tries again.
func TestARowThatFailsLeavesOthersATurn(t *testing.T) {
	w := newWaitingWorld(t)
	w.written("t_bad")
	w.written("t_good")
	errRefused := errors.New("refused")
	w.refuse = func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(t.Context(), `SELECT count(*) FROM search_read WHERE thread_id = 'waiting:t_bad'`).Scan(&n); err != nil || n > 0 {
			return err
		}
		return errRefused
	}
	for range 3 {
		if err := w.fill.CatchUp(t.Context(), slog.New(slog.DiscardHandler)); !errors.Is(err, errRefused) {
			t.Fatalf("the fill ended with %v, want %v", err, errRefused)
		}
	}
	if !w.oldIsRead() || w.waits() != 1 {
		t.Errorf("the older text is read: %v, and %d rows wait, want only the one that fails", w.oldIsRead(), w.waits())
	}
}

// PostgreSQL has no rows that wait, so its writes don't wake or slow the fill.
func TestPostgresDoesNotWaitForSQLiteMarks(t *testing.T) {
	for d, want := range map[Dialect]int{Postgres: 0, SQLite: 1} {
		f := NewSearchFill(d, 0, nil, nil)
		f.Soon(t.Context())
		if n := len(f.soon); n != want {
			t.Errorf("dialect %v: a write leaves %d calls for the fill, want %d", d, n, want)
		}
	}
}

// Rows are written a moment after a write, once for all writes of that moment.
func TestRowsOfAMomentAreGathered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newWaitingWorld(t)
		ctx, stop := context.WithCancel(t.Context())
		ended := make(chan struct{})
		go func() { defer close(ended); w.fill.Run(ctx, slog.New(slog.DiscardHandler)) }()
		defer func() { stop(); <-ended }()
		advance(waitingPause)
		steps := 0
		w.committed = func() { steps++ }
		for range 3 {
			w.rename("t_old")
			w.fill.Soon(t.Context())
			advance(waitingPause / 4)
		}
		if steps != 0 || w.waits() != 1 {
			t.Errorf("before the moment is over there were %d steps and %d rows wait, want 0 and 1", steps, w.waits())
		}
		advance(waitingPause)
		if steps != 1 || w.waits() != 0 {
			t.Errorf("after it there were %d steps and %d rows wait, want 1 and 0", steps, w.waits())
		}
	})
}

// advance lets d pass on the test's own clock, and waits until all is quiet.
func advance(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}
