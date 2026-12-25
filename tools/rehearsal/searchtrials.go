package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"
)

// fillKills is how often the server is killed before it has read everything.
const fillKills = 5

// enoughToRead is how many artifacts keep the server reading for a few seconds.
const enoughToRead = 2000

// searchTrials tries what is new when an upgrade goes on while people
// already use the server.
func (r *run) searchTrials(ctx context.Context, b before, whole tables) {
	_, before := b.rows[searchRead]
	if _, after := whole[searchRead]; before || !after {
		r.report.say("not tried: this upgrade reads no artifacts for search")
		return
	}
	r.report.failed(r.measureRoom(ctx, b), "measure the first start and the disk")
	r.report.failed(r.killWhileReading(ctx, b, whole), "kill the server while it reads for search")
	err := r.useWhileReading(ctx, b)
	if errors.Is(err, errAllRead) && r.artifacts < enoughToRead {
		r.report.say("not tried: using the server while it reads for search; %d artifacts are read too fast for it", r.artifacts)
		return
	}
	r.report.failed(err, "use the server while it reads for search")
}

// room is what a site's database takes on the disk, and how much PostgreSQL
// has written to its log so far, which it keeps for a while.
func (s site) room(ctx context.Context) (used, written int64, err error) {
	if s.pg == nil {
		for _, end := range []string{"", "-wal", "-shm"} {
			info, err := os.Stat(s.file() + end)
			if err != nil && !os.IsNotExist(err) {
				return 0, 0, err
			}
			if err == nil {
				used += info.Size()
			}
		}
		return used, 0, nil
	}
	db, err := s.open()
	if err != nil {
		return 0, 0, err
	}
	defer db.Close()
	err = db.QueryRowContext(ctx, `SELECT pg_database_size(current_database()), pg_wal_lsn_diff(pg_current_wal_lsn(), '0/0')::bigint`).Scan(&used, &written)
	return used, written, err
}

func megabytes(n int64) string { return fmt.Sprintf("%.1f MB", float64(n)/1e6) }

// measureRoom says how long the first start and the reading take when nobody
// uses the server, and how much disk they need.
func (r *run) measureRoom(ctx context.Context, b before) error {
	s, err := b.site.clone(ctx, "rehearsal_room")
	if err != nil {
		return err
	}
	defer r.drop(ctx, s)
	was, logged, err := s.room(ctx)
	if err != nil {
		return err
	}
	stop, most := make(chan struct{}), make(chan int64)
	go func() {
		top := was
		for {
			if now, _, err := s.room(ctx); err == nil {
				top = max(top, now)
			}
			select {
			case <-stop:
				most <- top
				return
			case <-time.After(5 * poll):
			}
		}
	}()
	srv, took, err := r.host.start(ctx, r.newServer, s)
	if err == nil {
		err = r.allRead(ctx, s, srv)
	}
	close(stop)
	top := <-most
	if err != nil {
		return err
	}
	all := time.Since(srv.started)
	if err := srv.stop(); err != nil {
		return err
	}
	is, now, err := s.room(ctx)
	if err != nil {
		return err
	}
	r.report.say("the first start answers after %s; search has read all %d artifacts %s after the start, with nobody else on the server",
		took.Round(time.Millisecond), len(b.rows["threads"].rows), all.Round(100*time.Millisecond))
	r.report.say("disk: the database takes %s before, at most %s on the way and %s after, so the upgrade needs %s free", megabytes(was), megabytes(top), megabytes(is), megabytes(top-was))
	if s.pg != nil {
		r.report.say("disk: PostgreSQL wrote %s to its log meanwhile, which it removes later", megabytes(now-logged))
	}
	return nil
}

// killWhileReading kills the server again and again before it has read
// everything, and compares the end with an upgrade nobody disturbed.
func (r *run) killWhileReading(ctx context.Context, b before, whole tables) error {
	s, err := b.site.clone(ctx, "rehearsal_reading")
	if err != nil {
		return err
	}
	defer r.drop(ctx, s)
	p, err := s.progress()
	if err != nil {
		return err
	}
	defer p.db.Close()
	total, kept, hit := len(b.rows["threads"].rows), 0, 0
	for k := 1; k <= fillKills; k++ {
		done, err := r.killAt(ctx, s, p, max(kept+1, total*k/(fillKills+1)))
		if err != nil {
			return fmt.Errorf("kill %d: %w", k, err)
		}
		if done < kept {
			r.report.problem("after kill %d only %d artifacts are read, %d were before", k, done, kept)
		}
		if kept = done; kept < total {
			hit++
		}
	}
	r.report.check(hit > 0, "the server was killed %d times before it had read all %d artifacts, the last time after %d; what was read stayed read", hit, total, kept)
	srv, took, err := r.host.start(ctx, r.newServer, s)
	if err != nil {
		return err
	}
	if err := r.allRead(ctx, s, srv); err != nil {
		return err
	}
	r.settle(ctx, s)
	r.findsMarks(ctx, r.marks, "after the kills")
	if err := srv.stop(); err != nil {
		return err
	}
	rows, err := s.read(ctx)
	if err != nil {
		return err
	}
	_, open := compareRows(whole, rows).sort(searchedRows)
	for _, g := range open {
		r.report.problem("after the kills, not as in an undisturbed upgrade: %s", g)
	}
	if len(open) == 0 {
		r.report.say("ok: the start after the kills took %s, and every row is as in an undisturbed upgrade, %d places with words among them", took.Round(time.Millisecond), len(rows[searchParts].rows))
	}
	return nil
}

// killAt starts the server, kills it once so many artifacts are read, and
// says how many are.
func (r *run) killAt(ctx context.Context, s site, p progress, want int) (int, error) {
	srv, _, err := r.host.start(ctx, r.newServer, s)
	if err != nil {
		return 0, err
	}
	defer srv.kill()
	if _, _, err := p.until(ctx, srv, func(done, left int) bool { return done >= want || left == 0 }); err != nil {
		return 0, err
	}
	srv.kill()
	done, _, err := p.read(ctx)
	return done, err
}

// useWhileReading works on a server that still reads: people search, write
// and delete, and an old CLI posts.
func (r *run) useWhileReading(ctx context.Context, b before) error {
	s, err := b.site.clone(ctx, "rehearsal_early")
	if err != nil {
		return err
	}
	defer r.drop(ctx, s)
	open, err := r.leaveOpen(ctx, s)
	if err != nil {
		return err
	}
	p, err := s.progress()
	if err != nil {
		return err
	}
	defer p.db.Close()
	srv, _, err := r.host.start(ctx, r.newServer, s)
	if err != nil {
		return err
	}
	defer srv.kill()
	stop := r.watchAnswers(ctx)
	owner := r.people[0]
	late, err := r.lastInLine(ctx, p)
	if err != nil {
		stop()
		return err
	}
	titles := r.search(ctx, owner, "checkout")
	r.report.check(len(titles.ids) > 0 && titles.in == "" && titles.reading, "a search while it reads finds titles and says that it still reads (%d found, reading: %t)", len(titles.ids), titles.reading)
	changed := r.changeEarly(ctx, owner, late)
	_, left, err := p.read(ctx)
	if err != nil {
		return err
	}
	r.report.check(left > 0, "all that was done while %d artifacts were not read yet", left)
	if err := r.allRead(ctx, s, srv); err != nil {
		return err
	}
	stop()
	r.checkEarly(ctx, owner, late, changed)
	open.goOn(ctx, r)
	if err := srv.stop(); err != nil {
		return err
	}
	for _, a := range alarms(srv.log) {
		r.report.problem("in the log of the server that was used while it read: %s", a)
	}
	return nil
}

// lastInLine are the owner's canvases that are read last: one to change, one
// to comment on, one to delete.
func (r *run) lastInLine(ctx context.Context, p progress) ([]mark, error) {
	unread, err := p.unread(ctx)
	if err != nil {
		return nil, err
	}
	var out []mark
	for _, id := range unread {
		if i := slices.IndexFunc(r.marks, func(m mark) bool { return m.artifact == id && m.canvas && m.who == r.people[0] }); i >= 0 {
			out = append(out, r.marks[i])
		}
		if len(out) == 3 {
			return out, nil
		}
	}
	return nil, fmt.Errorf("%w: %d artifacts were left", errAllRead, len(unread))
}

// Words that come in while the server reads, each into another place.
const (
	postedEarly    = "mốcđăngsớm"
	writtenEarly   = "mốcviếtsớm"
	commentedEarly = "mốcgópýsớm"
)

// changeEarly changes work the server has not read, and looks for it at once.
func (r *run) changeEarly(ctx context.Context, owner *person, late []mark) string {
	posted := r.agentWork(ctx, owner.agents[0], "Đăng sớm")
	r.do(ctx, owner.agents[0].key, "POST", "/posts", obj{"title": "Đăng sớm", "summary": "x", "thread_id": posted, "retry_id": "early",
		"attachments": []obj{{"template": "progress", "data": obj{"summary": "Có " + postedEarly}}}})
	r.write(ctx, owner, late[0].artifact, "Viết sớm", joined("Bản mới.", writtenEarly))
	posts := r.do(ctx, owner.token, "GET", "/threads/"+late[1].artifact, nil).list("posts")
	r.do(ctx, owner.token, "POST", "/replies", obj{"post_id": posts[len(posts)-1].str("id"), "kind": "comment", "text": "Xem " + commentedEarly})
	r.do(ctx, owner.token, "DELETE", "/artifacts/"+late[2].artifact, nil)
	r.must(ctx, r.cli, r.oldCLI, cliSession, "post", "--title", "CLI cũ lúc máy chủ đang đọc", "--new", "--template", "progress", "--data", `{"summary":"sớm"}`)
	r.must(ctx, r.cli, r.oldCLI, cliSession, "list")
	r.foundEarly(ctx, owner, "at once", posted, late)
	return posted
}

// foundEarly checks that search has what came in while the server read.
func (r *run) foundEarly(ctx context.Context, owner *person, when, posted string, late []mark) {
	for _, w := range []struct{ word, artifact, in string }{
		{postedEarly, posted, "text"}, {writtenEarly, late[0].artifact, "text"}, {commentedEarly, late[1].artifact, "answer"},
	} {
		f := r.search(ctx, owner, w.word)
		r.report.check(slices.Equal(f.ids, []string{w.artifact}) && f.in == w.in, "what came in while the server read is found %s, in %s (%d found, in %q)", when, w.in, len(f.ids), f.in)
	}
}

// checkEarly looks again when everything is read.
func (r *run) checkEarly(ctx context.Context, owner *person, late []mark, posted string) {
	r.foundEarly(ctx, owner, "at the end", posted, late)
	r.findsMarks(ctx, slices.DeleteFunc(slices.Clone(r.marks), func(m mark) bool { return slices.Contains(late, m) }), "used while it read")
	r.report.check(len(r.search(ctx, owner, late[0].word).ids) == 0, "the words of a version replaced meanwhile are not found")
	r.report.check(len(r.search(ctx, owner, late[2].word).ids) == 0, "the words of an artifact deleted meanwhile are not found")
	r.do(ctx, owner.token, "POST", "/artifacts/"+late[2].artifact+"/restore", nil)
	r.report.check(slices.Equal(r.search(ctx, owner, late[2].word).ids, []string{late[2].artifact}), "they are found again once it is restored")
}

// watchAnswers opens the library again and again, and the function it returns says how long that took.
func (r *run) watchAnswers(ctx context.Context) func() {
	stop := make(chan struct{})
	var took []time.Duration
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			began := time.Now()
			r.do(ctx, r.people[0].token, "GET", "/library?limit=50", nil)
			took = append(took, time.Since(began))
			select {
			case <-stop:
				return
			case <-time.After(5 * poll):
			}
		}
	})
	return func() {
		close(stop)
		wg.Wait()
		r.report.say("while it read, the library opened %d times: in the middle %s, at most %s", len(took), middle(took), slices.Max(took).Round(time.Millisecond))
	}
}

// openCanvas is a canvas somebody types in while the server is replaced, in
// an app whose canvases save themselves.
type openCanvas struct {
	t *today
}

const typedBefore, typedAfter = "Một.\n\nGõ dở lúc máy chủ được thay", "Một.\n\nGõ dở lúc máy chủ được thay, rồi gõ tiếp."

// leaveOpen starts the old release on the site once more and types, if that
// release has such canvases, then kills it.
func (r *run) leaveOpen(ctx context.Context, s site) (openCanvas, error) {
	if older(r.options.release, "v0.3.7") {
		return openCanvas{}, nil
	}
	srv, _, err := r.host.start(ctx, r.oldServer, s)
	if err != nil {
		return openCanvas{}, err
	}
	defer srv.kill()
	t := &today{r: r, n: &note{who: r.people[1]}, revision: 0, title: "Đang gõ"}
	if err := t.write(ctx, "Một."); err != nil {
		return openCanvas{}, err
	}
	if err := t.keep(ctx); err != nil {
		return openCanvas{}, err
	}
	return openCanvas{t}, t.write(ctx, typedBefore)
}

func (o openCanvas) goOn(ctx context.Context, r *run) {
	if o.t == nil {
		return
	}
	err := o.t.write(ctx, typedAfter)
	if err == nil {
		err = o.t.keep(ctx)
	}
	if err == nil {
		err = r.wantTexts(ctx, o.t.n, o.t.artifact, []string{"Một.", typedAfter})
	}
	if !r.report.failed(err, "go on typing in a canvas that was open when the old server was killed") {
		r.report.say("ok: a canvas that was open when the old server was killed goes on where it was, and is kept as one version")
	}
}
