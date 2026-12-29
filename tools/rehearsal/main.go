package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ok, err := rehearse(ctx, os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "rehearsal:", err)
	}
	if err != nil || !ok {
		stop()
		os.Exit(1)
	}
}

func rehearse(ctx context.Context, args []string) (bool, error) {
	var o options
	fs := flag.NewFlagSet("rehearsal", flag.ContinueOnError)
	fs.StringVar(&o.release, "from", "", "the release to upgrade from, such as v0.3.6")
	fs.StringVar(&o.oldServer, "old-server", "", "the released server program")
	fs.StringVar(&o.oldCLI, "old-cli", "", "the released CLI")
	fs.StringVar(&o.newServer, "new-server", "", "the commit's server program")
	fs.StringVar(&o.newCLI, "new-cli", "", "the commit's CLI")
	fs.StringVar(&o.mockdata, "mockdata", "", "tools/mockdata built from the release")
	fs.StringVar(&o.oldEditor, "old-editor", "", "the release's own client/packages/app-state/src/artifact/drafts.ts")
	fs.StringVar(&o.editors, "editors", "", "client/e2e/src/rehearsal/old-editor.ts, which uses it")
	fs.StringVar(&o.tab, "tab", "", "client/e2e/src/rehearsal/old-tab.ts; empty: no browser")
	fs.StringVar(&o.dir, "dir", "", "an empty folder for the data")
	fs.IntVar(&o.artifacts, "artifacts", 5000, "how many artifacts to make")
	fs.BoolVar(&o.onlyKills, "only-kills", false, "only kill the upgrade and compare the rows")
	pgURL := fs.String("postgres", "", "a PostgreSQL server's URL without a database; empty: SQLite")
	out := fs.String("report", "", "write the report here")
	name := fs.String("title", "Upgrade rehearsal", "the report's title")
	if err := fs.Parse(args); err != nil {
		return false, err
	}
	o.dumps = filepath.Dir(*out)
	if *pgURL != "" {
		o.pg = &postgres{url: strings.TrimRight(*pgURL, "/")}
	}
	rep := newReport(os.Stderr)
	err := rehearsal(ctx, o, rep)
	rep.failed(err, "the rehearsal stopped")
	return len(rep.problems) == 0, os.WriteFile(*out, []byte(rep.markdown(*name)), 0o600)
}

// rehearsal is one whole upgrade on one engine.
func rehearsal(ctx context.Context, o options, rep *report) error {
	r, err := newRun(ctx, o, rep)
	if err != nil {
		return err
	}
	defer r.close()
	defer func() { r.drop(context.WithoutCancel(ctx), r.site) }()
	defer func() { r.closeTeam(context.WithoutCancel(ctx)) }()
	engine := r.site.engine()

	rep.section("Filling the old release (%s)", engine)
	r.waitForDisk(ctx, false)
	srv, err := r.fillOld(ctx)
	r.waitForDisk(ctx, true)
	if err != nil {
		return err
	}
	if o.onlyKills {
		return r.onlyKills(ctx, srv)
	}
	b, srv, err := r.upgrade(ctx, srv)
	if err != nil {
		return err
	}
	defer r.drop(ctx, b.site)
	rep.failed(srv.stop(), "stop the new server")
	for _, a := range alarms(srv.log) {
		rep.problem("in the server's log: %s", a)
	}

	rep.section("The upgrade alone: every row and file (%s)", engine)
	whole, ran, err := r.upgradeAlone(ctx, b)
	if err != nil {
		return err
	}
	rep.section("How long the start takes (%s)", engine)
	r.timeStarts(ctx, b)
	if o.pg != nil {
		r.timeMigrations(ctx, b)
	}
	rep.section("Search reads the older artifacts while the server runs (%s)", engine)
	r.searchTrials(ctx, b, whole)
	r.kills(ctx, b, whole, ran)
	rep.section("The way back to the old release (%s)", engine)
	r.listForTeam(ctx, r.site)
	r.wayBack(ctx, b, r.site, ran)
	return nil
}

// fillOld starts the released server, fills it and restarts it as Hosted runs it.
func (r *run) fillOld(ctx context.Context) (*server, error) {
	srv, _, err := r.host.start(ctx, r.oldServer, r.site)
	if err != nil {
		return nil, err
	}
	if err := r.seedWorld(ctx); err != nil {
		srv.kill()
		return nil, err
	}
	r.fill(ctx)
	if err := r.openTeam(ctx); err != nil {
		srv.kill()
		return nil, err
	}
	r.invited = r.inviteStranger(ctx, "truoc@rehearsal.test")
	if err := srv.stop(); err != nil {
		return nil, err
	}
	if err := r.backdate(ctx); err != nil {
		return nil, err
	}
	r.host.locked = true
	srv, _, err = r.host.start(ctx, r.oldServer, r.site)
	return srv, err
}

// upgrade replaces the server while a browser tab and a waiting CLI stay
// open, compares what everybody sees, and goes on using it.
func (r *run) upgrade(ctx context.Context, srv *server) (before, *server, error) {
	var b before
	r.report.section("What people, agents and strangers see before and after (%s)", r.site.engine())
	waiting, err := r.startWaiting(ctx)
	if err != nil {
		return b, nil, err
	}
	t, err := r.openTab(ctx)
	if err != nil {
		return b, nil, err
	}
	defer t.close()
	r.allTold(ctx, r.site)
	b.seen = r.look(ctx)
	for _, n := range r.notes {
		was := *n
		b.notes = append(b.notes, &was)
	}
	r.report.say("%d answers compared", len(b.seen))
	if err := srv.stop(); err != nil {
		return b, nil, err
	}
	left, err := r.leaveWaiting(ctx, r.site)
	if err != nil {
		return b, nil, err
	}
	if b.site, err = r.site.clone(ctx, "rehearsal_before"); err != nil {
		return b, nil, err
	}
	srv, _, err = r.host.start(ctx, r.newServer, r.site)
	if err != nil {
		return b, nil, err
	}
	r.upgraded = time.Now()
	if err := r.findsWaiting(ctx, r.site, srv, left); err != nil {
		return b, srv, err
	}
	r.settle(ctx, r.site)
	if err := r.allRead(ctx, r.site, srv); err != nil {
		return b, srv, err
	}
	// The rules for the answers look at the old rows too.
	if err := r.readBefore(ctx, &b); err != nil {
		return b, srv, err
	}
	b.lookedFrom = time.Now()
	seen := r.look(ctx)
	b.lookedTo = time.Now()
	r.report.differences(compareAnswers(b.seen, seen), from(r.options.release, b.upgradeAnswers()))

	r.report.section("Going on where the old server stopped (%s)", r.site.engine())
	for _, w := range waiting {
		w.finish(ctx, r)
	}
	t.goOn(ctx, r)
	r.use(ctx)
	return b, srv, nil
}

// readBefore reads the copy of the old data and makes the backup of it.
func (r *run) readBefore(ctx context.Context, b *before) error {
	var err error
	if b.rows, err = b.site.read(ctx); err != nil {
		return err
	}
	if b.files, err = hashes(b.site.data()); err != nil {
		return err
	}
	b.archive = filepath.Join(r.dir, "before.tar.gz")
	_, err = r.host.command(ctx, r.oldServer, b.site, "backup", b.archive)
	return err
}
