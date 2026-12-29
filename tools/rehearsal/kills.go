package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Killing the upgrade: inside and just after every migration, and at moments
// spread over the whole start. After the next start the database must be
// exactly that of an upgrade nobody disturbed: every row of every table, the
// tables and indexes themselves, and what SQLite's search index holds.

const (
	schemaTable = "the schema"
	indexTable  = "the search index"
	// spreadKills is how many moments of the start are tried.
	spreadKills = 24
)

// readAll is every row the site has, with its schema and SQLite's search
// index as two more tables.
func (s site) readAll(ctx context.Context) (tables, error) {
	out, err := s.read(ctx)
	if err != nil {
		return nil, err
	}
	db, err := s.open()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if out[schemaTable], err = readSchema(ctx, db, s.engine()); err != nil {
		return nil, err
	}
	if s.pg == nil {
		out[indexTable], err = readIndex(ctx, db)
	}
	return out, err
}

// empty names the tables without a row: what the kills can say nothing about.
func (t tables) empty() []string {
	var out []string
	for name, x := range t {
		if len(x.rows) == 0 {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// onlyKills is the short rehearsal: the old data is left as it was filled,
// upgraded once undisturbed and then with every kill.
func (r *run) onlyKills(ctx context.Context, old *server) error {
	// The old release deletes the content of copies removed long ago too:
	// done before, it is no difference the upgrade makes.
	r.settle(ctx, r.site)
	r.allTold(ctx, r.site)
	if err := old.stop(); err != nil {
		return err
	}
	none, err := r.site.fillRest(ctx)
	if err != nil {
		return err
	}
	if err := r.workOff(ctx); err != nil {
		return err
	}
	b := before{site: r.site}
	if err := r.readBefore(ctx, &b); err != nil {
		return err
	}
	for _, name := range b.rows.empty() {
		why := none[name]
		if why == nil {
			why = errRemoved
		}
		r.report.problem("%s has no row, so the kills say nothing about it: %v", name, why)
	}
	r.report.section("The upgrade alone: every row and file (%s)", r.site.engine())
	whole, ran, err := r.upgradeAlone(ctx, b)
	if err != nil {
		return err
	}
	r.kills(ctx, b, whole, ran)
	return nil
}

var errRemoved = errors.New("the old release removed its rows")

// workOff lets the old release do what it does by itself with the made rows,
// such as closing requests nobody waits for: a server does so at every start,
// so done before, it is no difference the upgrade or a kill makes. It is over
// when no row changes for a lull.
func (r *run) workOff(ctx context.Context) error {
	srv, _, err := r.host.start(ctx, r.oldServer, r.site)
	if err != nil {
		return err
	}
	var was tables
	changing := errors.New("nothing was read")
	done := until(ctx, func() bool {
		time.Sleep(lull)
		is, err := r.site.read(ctx)
		if err != nil {
			changing = err
			return false
		}
		if was != nil {
			changing = unlike(compareExactly(was, is), volatileRows)
		}
		was = is
		return changing == nil
	})
	if !done {
		r.report.problem("the old release goes on changing the made rows: %v", changing)
	}
	return srv.stop()
}

func (r *run) kills(ctx context.Context, b before, whole tables, ran []int64) {
	r.report.section("Killed inside each migration and started again (%s)", r.site.engine())
	r.report.say("tables without a row before the upgrade: %v", b.rows.empty())
	r.waitForDisk(ctx, false)
	r.interrupt(ctx, b, whole, ran)
	r.killAnywhere(ctx, b, whole)
}

// readSchema is every column, index, constraint, trigger, view and function,
// apart from what the rehearsal added.
func readSchema(ctx context.Context, db *sql.DB, engine string) (table, error) {
	q := `SELECT type || ' ' || name || ': ' || coalesce(sql, '') FROM sqlite_master
WHERE name NOT LIKE 'rehearsal%' AND tbl_name NOT LIKE 'rehearsal%'`
	if engine == enginePostgres {
		q = `SELECT 'column ' || table_name || '.' || column_name || ': ' || concat_ws(' ', ordinal_position, data_type, is_nullable, column_default, identity_generation)
  FROM information_schema.columns WHERE table_schema = 'public' AND table_name NOT LIKE 'rehearsal%'
UNION ALL SELECT 'index ' || indexname || ': ' || indexdef FROM pg_indexes WHERE schemaname = 'public' AND tablename NOT LIKE 'rehearsal%'
UNION ALL SELECT 'constraint ' || conrelid::regclass || ' ' || conname || ': ' || pg_get_constraintdef(oid) FROM pg_constraint
  WHERE connamespace = 'public'::regnamespace AND conrelid::regclass::text NOT LIKE 'rehearsal%'
UNION ALL SELECT 'trigger ' || tgrelid::regclass || ' ' || tgname || ': ' || pg_get_triggerdef(oid) FROM pg_trigger WHERE NOT tgisinternal AND tgname NOT LIKE 'rehearsal%'
UNION ALL SELECT 'view ' || viewname || ': ' || definition FROM pg_views WHERE schemaname = 'public'
UNION ALL SELECT 'function ' || proname || ': ' || prosrc FROM pg_proc WHERE pronamespace = 'public'::regnamespace AND proname NOT LIKE 'rehearsal%'`
	}
	return listed(ctx, db, q)
}

// readIndex is every word of SQLite's search index with the row it is in.
// Reading it needs a table of its own, which only this connection sees.
func readIndex(ctx context.Context, db *sql.DB) (table, error) {
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, `CREATE VIRTUAL TABLE temp.rehearsal_words USING fts5vocab(main, threads_search, instance)`); err != nil {
		return table{}, err
	}
	return listed(ctx, db, `SELECT DISTINCT doc || ': ' || term FROM temp.rehearsal_words`)
}

// listed is a table of one column, without a key.
func listed(ctx context.Context, db *sql.DB, q string) (table, error) {
	lines, err := column(ctx, db, q)
	t := table{columns: []string{"line"}, rows: map[string]row{}}
	for _, l := range lines {
		t.put(l, row{"line": l})
	}
	return t, err
}

// compareExactly is compareRows where nothing may be new either: tables and
// columns count too. Both databases ran the same release.
func compareExactly(want, got tables) differences {
	out := compareRows(want, got)
	for name, t := range got {
		old, ok := want[name]
		if !ok {
			out.add(difference{where: name, kind: gained, is: fmt.Sprintf("a table of %d rows", len(t.rows))})
			continue
		}
		for _, c := range t.columns {
			if !slices.Contains(old.columns, c) {
				out.add(difference{where: name + "." + c, kind: gained, is: "a column"})
			}
		}
	}
	return out
}

// sameAs says how the site differs from an undisturbed upgrade in what the
// rules don't expect.
func (s site) sameAs(ctx context.Context, whole tables, rules []rule) error {
	rows, err := s.readAll(ctx)
	if err != nil {
		return err
	}
	if !slices.Equal(rows.versions(), whole.versions()) {
		return fmt.Errorf("it ended at %v, not at %v", rows.versions(), whole.versions())
	}
	return unlike(compareExactly(whole, rows), rules)
}

// unlike is an error that names every kind of difference.
func unlike(d differences, rules []rule) error {
	_, open := d.sort(rules)
	if len(open) == 0 {
		return nil
	}
	said := make([]string, len(open))
	for i, g := range open {
		said[i] = g.String()
	}
	return fmt.Errorf("%d kinds of rows differ: %s", len(open), strings.Join(said, "; "))
}

// finish waits until the server that was started on what a kill left has
// nothing left to do, and compares. A server that ends by itself is a problem;
// it is started once more, to say if that is all it takes.
func (r *run) finish(ctx context.Context, s site, srv *server, whole tables) (time.Duration, error) {
	took, err := r.finishStart(ctx, s, srv, whole)
	if !errors.Is(err, errGone) {
		return took, err
	}
	return 0, onceMore(err, func() (time.Duration, error) {
		srv, err := r.host.spawn(r.newServer, s)
		if err != nil {
			return 0, err
		}
		return r.finishStart(ctx, s, srv, whole)
	})
}

// onceMore adds to why the first start after a kill ended how the second went.
func onceMore(first error, start func() (time.Duration, error)) error {
	took, err := start()
	if err != nil {
		return fmt.Errorf("%w; the start after that didn't finish either: %w", first, err)
	}
	return fmt.Errorf("%w; the start after that finished after %s and every row is as in an undisturbed upgrade", first, took)
}

func (r *run) finishStart(ctx context.Context, s site, srv *server, whole tables) (time.Duration, error) {
	took, err := srv.healthy(ctx, r.host)
	if err == nil {
		r.settle(ctx, s)
		err = r.allRead(ctx, s, srv)
	}
	if err != nil {
		srv.kill()
		return 0, fmt.Errorf("the next start: %w", err)
	}
	if err := srv.stop(); err != nil {
		return 0, err
	}
	return took.Round(time.Millisecond), s.sameAs(ctx, whole, from(r.options.release, killedRows))
}

// killAnywhere kills the first start at moments spread over all it does,
// from its first step to the last artifact read for search, and says which
// versions the database was at then.
func (r *run) killAnywhere(ctx context.Context, b before, whole tables) {
	all, err := r.timeWhole(ctx, b)
	if r.report.failed(err, "time a whole start") {
		return
	}
	hit := map[int64]int{}
	same := 0
	for i := range spreadKills {
		after := all * time.Duration(i) / spreadKills
		version, err := r.killAfter(ctx, b, whole, after)
		if r.report.failed(err, fmt.Sprintf("killed %s after the start, at version %d", after.Round(time.Millisecond), version)) {
			continue
		}
		hit[version]++
		same++
	}
	r.report.check(same == spreadKills, "%d of %d kills spread over the %s of a first start left nothing behind; kills by the version the database was at: %v",
		same, spreadKills, all.Round(time.Millisecond), hit)
}

func (r *run) timeWhole(ctx context.Context, b before) (time.Duration, error) {
	s, err := b.site.clone(ctx, "rehearsal_whole")
	if err != nil {
		return 0, err
	}
	defer r.drop(ctx, s)
	srv, _, err := r.host.start(ctx, r.newServer, s)
	if err != nil {
		return 0, err
	}
	defer srv.kill()
	err = r.allRead(ctx, s, srv)
	return time.Since(srv.started), err
}

func (r *run) killAfter(ctx context.Context, b before, whole tables, after time.Duration) (int64, error) {
	s, err := b.site.clone(ctx, "rehearsal_anywhere")
	if err != nil {
		return 0, err
	}
	defer r.drop(ctx, s)
	srv, err := r.host.spawn(r.newServer, s)
	if err != nil {
		return 0, err
	}
	time.Sleep(after)
	srv.kill()
	version, err := s.version(ctx)
	if err != nil {
		return 0, err
	}
	if srv, err = r.host.spawn(r.newServer, s); err != nil {
		return version, err
	}
	_, err = r.finish(ctx, s, srv, whole)
	return version, err
}

// killBetween kills the server just after PostgreSQL has kept a migration,
// before the next one: the rehearsal's wish for the whole versions table waits
// behind the migration, so it is granted the moment the migration is kept,
// and the server's next look at the table waits behind it.
func (r *run) killBetween(ctx context.Context, s site, version, previous int64) (*server, error) {
	if err := s.exec(ctx, holdStatements(version, previous, beforeEnd)...); err != nil {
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
	defer srv.kill()
	if err := l.waited(ctx, func() bool { return !srv.running() || r.answers(ctx) }); err != nil {
		return nil, err
	}
	locked := make(chan error, 1)
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	go func() {
		_, err := tx.ExecContext(ctx, `LOCK TABLE schema_migrations IN ACCESS EXCLUSIVE MODE`)
		locked <- err
	}()
	if err := l.queued(ctx, `NOT granted AND mode = 'AccessExclusiveLock' AND relation = 'schema_migrations'::regclass`); err != nil {
		return nil, err
	}
	if _, err := l.conn.ExecContext(ctx, `SELECT pg_advisory_unlock($1)`, holdKey); err != nil {
		return nil, err
	}
	if err := <-locked; err != nil {
		return nil, err
	}
	srv.kill()
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		return nil, err
	}
	if err := s.at(ctx, version); err != nil {
		return nil, err
	}
	return r.host.spawn(r.newServer, s)
}
