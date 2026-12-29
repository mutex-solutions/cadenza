package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// before is the old server's data as the upgrade finds it.
type before struct {
	site  site
	rows  tables
	files map[string]string // file on disk → hash
	// archive is the backup the old release's own command made.
	archive string
	seen    map[string][]byte // what everybody saw
	notes   []*note           // the canvases of notes.go as they were
	// lookedFrom and lookedTo are when everybody looked again, after the upgrade.
	lookedFrom, lookedTo time.Time
}

// upgradeAlone upgrades a copy that nobody uses and compares every row and
// file. The result is what interrupted upgrades must reach too.
func (r *run) upgradeAlone(ctx context.Context, b before) (tables, []int64, error) {
	s, err := b.site.clone(ctx, "rehearsal_alone")
	if err != nil {
		return nil, nil, err
	}
	defer r.drop(ctx, s)
	srv, _, err := r.host.start(ctx, r.newServer, s)
	if err != nil {
		return nil, nil, err
	}
	r.settle(ctx, s)
	if err := r.allRead(ctx, s, srv); err != nil {
		srv.kill()
		return nil, nil, err
	}
	if err := srv.stop(); err != nil {
		return nil, nil, err
	}
	rows, err := s.readAll(ctx)
	if err != nil {
		return nil, nil, err
	}
	ran := newVersions(b.rows, rows)
	r.report.say("migrations that ran: %v; %d rows in %d tables before", ran, b.rows.count(), len(b.rows))
	r.report.differences(compareRows(b.rows, rows), from(r.options.release, b.upgradeRows()))
	r.compareFiles(b, s)
	if _, reads := rows[searchParts]; reads && s.pg == nil {
		wrong, all, err := s.indexWrong(ctx)
		if err != nil {
			return nil, nil, err
		}
		r.report.check(all > 0 && wrong == 0, "of %d rows of the word index, %d don't hold exactly the words of their artifact", all, wrong)
	}
	return rows, ran, nil
}

func (t tables) count() int {
	n := 0
	for _, x := range t {
		n += len(x.rows)
	}
	return n
}

func (r *run) drop(ctx context.Context, s site) {
	r.report.failed(s.remove(ctx), "remove "+s.name)
}

// settle waits until the server is done deleting the content of copies removed long ago.
func (r *run) settle(ctx context.Context, s site) {
	db, err := s.open()
	if r.report.failed(err, "open the database") {
		return
	}
	defer db.Close()
	left := -1
	done := until(ctx, func() bool {
		err = db.QueryRowContext(ctx, `SELECT count(*) FROM copies WHERE removed_at IS NOT NULL AND content LIKE '%`+goneText+`%'`).Scan(&left)
		return err == nil && left == 0
	})
	if !done {
		r.report.problem("the content of %d copies removed more than 7 days ago is still there (%v); the server's log: %s", left, err, cleanUps(filepath.Join(s.dir, "server.log")))
	}
}

// timeStarts measures how long people wait while the server is replaced.
func (r *run) timeStarts(ctx context.Context, b before) {
	const rounds = 3
	var plain, first, second []time.Duration
	for i := range rounds {
		s, err := b.site.clone(ctx, fmt.Sprintf("rehearsal_time%d", i))
		if r.report.failed(err, "copy the data") {
			return
		}
		plain = append(plain, r.startOnce(ctx, r.oldServer, s))
		first = append(first, r.startOnce(ctx, r.newServer, s))
		second = append(second, r.startOnce(ctx, r.newServer, s))
		r.drop(ctx, s)
	}
	r.report.say("from starting the program to a healthy answer, the middle of %d: old release %s, new version with the migrations %s, new version again %s",
		rounds, middle(plain), middle(first), middle(second))
}

func middle(d []time.Duration) time.Duration {
	slices.Sort(d)
	return d[len(d)/2].Round(time.Millisecond)
}

func (r *run) startOnce(ctx context.Context, bin string, s site) time.Duration {
	srv, took, err := r.host.start(ctx, bin, s)
	if r.report.failed(err, "start") {
		return 0
	}
	r.report.failed(srv.stop(), "stop")
	return took
}

// timeMigrations says how long each migration takes, by PostgreSQL's own clock.
func (r *run) timeMigrations(ctx context.Context, b before) {
	s, err := b.site.clone(ctx, "rehearsal_times")
	if r.report.failed(err, "copy the data") {
		return
	}
	defer r.drop(ctx, s)
	if r.report.failed(s.exec(ctx, timerStatements()...), "set the timer") {
		return
	}
	r.startOnce(ctx, r.newServer, s)
	db, err := s.open()
	if r.report.failed(err, "open the database") {
		return
	}
	defer db.Close()
	times, err := column(ctx, db, `SELECT version || ': ' || round(ms::numeric, 1) || ' ms' FROM rehearsal_times ORDER BY version`)
	if !r.report.failed(err, "read the times") {
		r.report.say("each migration in PostgreSQL: %s", strings.Join(times, ", "))
	}
}

// interrupt kills the upgrade inside every migration, starts it again and
// compares the result with an upgrade nobody disturbed.
func (r *run) interrupt(ctx context.Context, b before, whole tables, ran []int64) {
	had := b.rows.versions()
	previous := had[len(had)-1]
	for i, v := range ran {
		next := int64(0)
		if i+1 < len(ran) {
			next = ran[i+1]
		}
		for _, at := range []moment{firstChange, beforeEnd, justAfter} {
			took, err := r.interruptAt(ctx, b, whole, place{version: v, previous: previous, next: next, at: at})
			switch {
			case errors.Is(err, errNeverHeld) && at == firstChange && b.site.pg == nil:
				r.report.say("migration %d writes no row, so there is no kill at its first change", v)
			case errors.Is(err, errNeverHeld) && at == firstChange:
				r.report.say("migration %d changes no table's shape, so there is no kill at its first change", v)
			case err != nil:
				r.report.problem("migration %d killed %s (the next start took %s): %v", v, at, took, err)
			default:
				r.report.say("ok: migration %d killed %s; the next start finished after %s and every row is as in an undisturbed upgrade", v, at, took)
			}
		}
		previous = v
	}
}

// place is where the upgrade is killed: a migration, those before and after it (0: the last), and when in it.
type place struct {
	version, previous, next int64
	at                      moment
}

func (r *run) interruptAt(ctx context.Context, b before, whole tables, p place) (time.Duration, error) {
	s, err := b.site.clone(ctx, fmt.Sprintf("rehearsal_kill%d", p.version))
	if err != nil {
		return 0, err
	}
	defer r.drop(ctx, s)
	var srv *server
	switch {
	case s.pg == nil && p.at == justAfter:
		srv, err = r.killSQLiteAfter(ctx, s, p)
	case s.pg == nil:
		srv, err = r.killSQLite(ctx, s, p)
	case p.at == justAfter:
		srv, err = r.killBetween(ctx, s, p.version, p.previous)
	default:
		srv, err = r.killPostgres(ctx, s, p.version, p.previous, p.at)
	}
	if err != nil {
		return 0, err
	}
	return r.finish(ctx, s, srv, whole)
}

// killPostgres kills the server while PostgreSQL waits inside a migration,
// and starts it again while the dead server's session is still there.
func (r *run) killPostgres(ctx context.Context, s site, version, previous int64, at moment) (*server, error) {
	if err := s.exec(ctx, holdStatements(version, previous, at)...); err != nil {
		return nil, err
	}
	l, err := takeLock(ctx, s)
	if err != nil {
		return nil, err
	}
	defer l.release()
	srv, err := r.host.spawn(r.newServer, s)
	if err != nil {
		return nil, err
	}
	if err := l.waited(ctx, func() bool { return !srv.running() || r.answers(ctx) }); err != nil {
		srv.kill()
		return nil, err
	}
	srv.kill()
	if err := s.at(ctx, previous); err != nil {
		return nil, err
	}
	srv, err = r.host.spawn(r.newServer, s)
	if err != nil {
		return nil, err
	}
	time.Sleep(time.Second) // the dead session still holds its locks: the new server has to wait, not give up
	if !srv.running() {
		r.report.say("migration %d killed %s: the next start gave up while the dead server's session was still open", version, at)
	}
	return srv, nil
}

// answers says if a server is up already.
func (r *run) answers(ctx context.Context) bool {
	status, _ := r.get(ctx, "/healthz")
	return status == 200
}

// killSQLite kills the server while SQLite counts inside a migration.
func (r *run) killSQLite(ctx context.Context, s site, p place) (*server, error) {
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	tables, err := tableNames(ctx, db, s.engine())
	if err != nil {
		return nil, err
	}
	tables = slices.DeleteFunc(tables, func(name string) bool { return name == versionsTable })
	if err := execAll(ctx, db, endless(p.version, p.previous, p.at, tables)); err != nil {
		return nil, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `PRAGMA busy_timeout = 0`); err != nil {
		return nil, err
	}
	srv, err := r.host.spawn(r.newServer, s)
	if err != nil {
		return nil, err
	}
	defer srv.kill()
	// A migration that counts writes for ever; one that only works for a while is over then.
	for since := time.Now(); time.Since(since) < time.Second; time.Sleep(poll) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !srv.running() {
			return nil, fmt.Errorf("the server ended by itself (%w): %s", srv.err, srv.tail())
		}
		if r.answers(ctx) {
			return nil, errNeverHeld
		}
		if s.at(ctx, p.previous) != nil || !writing(ctx, conn) {
			since = time.Now()
		}
	}
	srv.kill()
	if err := errors.Join(conn.Close(), db.Close()); err != nil { // so that whoever opens it next finds it as after a crash
		return nil, err
	}
	if err := s.at(ctx, p.previous); err != nil {
		return nil, err
	}
	return r.again(ctx, s)
}

// killSQLiteAfter kills the server just after SQLite has kept a migration. The
// next one is held, so the server can't be past it; after the last one it is
// killed the moment the migration shows.
func (r *run) killSQLiteAfter(ctx context.Context, s site, p place) (*server, error) {
	if p.next != 0 {
		if err := s.exec(ctx, endless(p.next, p.version, beforeEnd, nil)...); err != nil {
			return nil, err
		}
	}
	srv, err := r.host.spawn(r.newServer, s)
	if err != nil {
		return nil, err
	}
	defer srv.kill()
	for s.at(ctx, p.version) != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !srv.running() {
			return nil, fmt.Errorf("the server ended by itself (%w): %s", srv.err, srv.tail())
		}
		time.Sleep(poll / 10)
	}
	srv.kill()
	return r.again(ctx, s)
}

// again starts the server on what a kill in SQLite left.
func (r *run) again(ctx context.Context, s site) (*server, error) {
	if err := s.endEndless(ctx); err != nil {
		return nil, err
	}
	return r.host.spawn(r.newServer, s)
}

// at checks that a database's newest migration is this one.
func (s site) at(ctx context.Context, version int64) error {
	now, err := s.version(ctx)
	if err != nil {
		return err
	}
	if now != version {
		return fmt.Errorf("the database is at version %d, not %d", now, version)
	}
	return nil
}

// version is the database's newest migration.
func (s site) version(ctx context.Context) (int64, error) {
	db, err := s.open()
	if err != nil {
		return 0, err
	}
	defer db.Close()
	var now int64
	err = db.QueryRowContext(ctx, `SELECT max(version) FROM schema_migrations`).Scan(&now)
	return now, err
}
