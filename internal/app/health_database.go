package app

import (
	"context"
	"fmt"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
)

// healthSilence is how long nothing may get through to the database, neither
// a check nor anybody's write, before late checks mean that it is failing.
// With a probe every 10 to 15 s a database that hangs is seen within about
// 30 s.
const healthSilence = 15 * time.Second

// databaseHealth tells a database that is only busy from one that is failing.
// A check that is late says no more than that others were first, so it takes
// several in a row, and nobody else's write in that time. An error of the
// database itself counts at once.
type databaseHealth struct {
	misses    int       // late checks in a row
	since     time.Time // when the first of them started
	failing   bool
	failingAt time.Time
	// running is the check that didn't come back in its time, if any: it may
	// hold the database's only right to write, so no other starts beside it.
	running chan error
}

// check runs one check until ctx ends. slow says that err is only a late
// check of a database that still works.
func (d *databaseHealth) check(ctx context.Context, store infrastructure.Store) (slow bool, err error) {
	start := time.Now()
	err = d.probe(ctx, store)
	switch {
	case err == nil:
		*d = databaseHealth{}
		return false, nil
	case !sqlstore.IsLate(err):
		d.fail()
		return false, err
	}
	if d.misses == 0 {
		d.since = start
	}
	d.misses++
	wrote := store.LastWrite()
	if d.failing {
		d.failing = !wrote.After(d.failingAt)
		return !d.failing, err
	}
	quiet := d.since
	if wrote.After(quiet) {
		quiet = wrote
	}
	if d.misses > 1 && time.Since(quiet) >= healthSilence {
		d.fail()
	}
	return !d.failing, err
}

func (d *databaseHealth) fail() {
	if !d.failing {
		d.failing, d.failingAt = true, time.Now()
	}
}

// probe reads and writes once, and answers when ctx ends even if the database
// doesn't: a write to a disk that hangs can't be interrupted.
func (d *databaseHealth) probe(ctx context.Context, store infrastructure.Store) error {
	if len(d.running) > 0 { // the last one ended after its time; ask anew
		d.running = nil
	}
	if d.running == nil {
		done := make(chan error, 1)
		d.running = done
		go func() {
			defer func() {
				if v := recover(); v != nil {
					done <- fmt.Errorf("the database check panicked: %v", v)
				}
			}()
			done <- readAndWrite(ctx, store)
		}()
	}
	select {
	case err := <-d.running:
		d.running = nil
		return err
	case <-ctx.Done():
		return fmt.Errorf("the database check has no answer yet: %w", ctx.Err())
	}
}

// readAndWrite reads (ping) and writes one small setting through the same
// path every other write takes.
func readAndWrite(ctx context.Context, store infrastructure.Store) error {
	if err := store.Ping(ctx); err != nil {
		return err
	}
	return store.Settings().SetSetting(ctx, healthKey, time.Now().UTC().Format(time.RFC3339))
}
