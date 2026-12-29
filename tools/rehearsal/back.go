package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// wayBack goes back to the old release after people used the new one, with
// the steps of docs/maintainers/hosted-runbook.md ("Going back").
func (r *run) wayBack(ctx context.Context, b before, used site, ran []int64) {
	r.startsOrRefuses(ctx, used, len(ran) > 0)
	s, err := used.clone(ctx, "rehearsal_back")
	if r.report.failed(err, "copy the used server") {
		return
	}
	defer r.drop(ctx, s)
	r.restoreOriginal(ctx, s)
	r.goBack(ctx, b, s)
	r.lostOnTheWayBack(ctx, b, used)
}

// goBack saves which links are open in s, restores the backup in place,
// closes again what was closed since, and only then starts the server. What
// it would show without the closing is looked at in a copy.
func (r *run) goBack(ctx context.Context, b before, s site) {
	saved := filepath.Join(s.dir, "open-links.json")
	if _, err := r.host.command(ctx, r.newServer, s, "open-links", "save", saved); r.report.failed(err, "save which links are open") {
		return
	}
	if _, err := r.host.command(ctx, r.oldServer, s, "restore", b.archive, "--force"); r.report.failed(err, "restore the backup with the old release") {
		return
	}
	open, err := s.clone(ctx, "rehearsal_open")
	if !r.report.failed(err, "copy the restored server") {
		defer r.drop(ctx, open)
		r.lookAtRestored(ctx, b, open)
	}
	r.closeAgain(ctx, s, saved)
}

// lookAtRestored starts the old release on a restored backup nobody closed
// anything in, and compares what everybody sees with what they saw before.
func (r *run) lookAtRestored(ctx context.Context, b before, s site) {
	srv, took, err := r.host.start(ctx, r.oldServer, s)
	if r.report.failed(err, "start the old release on the restored backup") {
		return
	}
	r.report.say("ok: the old release restores its backup in place and starts on it (%s)", took.Round(1e6))
	r.report.check(r.showing(ctx, r.closed) == len(r.closed), "without open-links all %d public links that were removed, taken down or switched off after the backup would be open again", len(r.closed))
	r.signedOut(ctx)
	r.notes = b.notes
	seen := r.look(ctx)
	r.report.differences(compareAnswers(b.seen, seen), append([]rule{offerIsOver(r.signedIn)}, backRules...))
	r.report.failed(srv.stop(), "stop the old release")
}

// closeAgain closes what the restore opened, with the new release's program
// on the old release's database that never ran since the restore, starts it
// and looks at every link.
func (r *run) closeAgain(ctx context.Context, s site, saved string) {
	listed, err := r.host.command(ctx, r.newServer, s, "open-links", "check", saved)
	if r.report.failed(err, "list what the restore opened again") {
		return
	}
	r.report.check(len(listed.list("links")) >= len(r.closed), "open-links check lists %d links that are open again, and %d that show an older text", len(listed.list("links")), len(listed.list("older")))
	r.checkLostShares(listed)
	if _, err := r.host.command(ctx, r.newServer, s, "open-links", "close", saved); r.report.failed(err, "close them again") {
		return
	}
	left, err := r.host.command(ctx, r.newServer, s, "open-links", "check", saved)
	if r.report.failed(err, "list what is still open") {
		return
	}
	r.report.check(len(left.list("links"))+len(left.list("accounts"))+len(left.list("shares")) == 0,
		"after open-links close, check lists %d links, %d accounts and %d changes to Share",
		len(left.list("links")), len(left.list("accounts")), len(left.list("shares")))
	srv, _, err := r.host.start(ctx, r.oldServer, s)
	if r.report.failed(err, "start the old release after closing links") {
		return
	}
	gone := r.answering(ctx, r.closed, http.StatusNotFound)
	r.report.check(gone > 0 && gone == len(r.closed), "after open-links close %d of the %d links that were closed after the backup say that nothing is there", gone, len(r.closed))
	open := r.stillOpen()
	r.report.check(len(open) > 0 && r.showing(ctx, open) == len(open), "after open-links close all %d other public links are open", len(open))
	r.report.failed(srv.stop(), "stop the old release")
}

// stillOpen are the public links that nobody closed, before the backup or after.
func (r *run) stillOpen() []publicLink {
	return slices.DeleteFunc(slices.Clone(r.links), func(l publicLink) bool {
		return !l.live || slices.ContainsFunc(r.closed, func(c publicLink) bool { return c.url == l.url })
	})
}

// showing counts the links whose page shows its text.
func (r *run) showing(ctx context.Context, links []publicLink) int {
	n := 0
	for _, l := range links {
		if status, body := r.get(ctx, l.url); status == http.StatusOK && strings.Contains(string(body), l.text) {
			n++
		}
	}
	return n
}

// answering counts the links closed with status: a server that fails, or
// doesn't answer, closed nothing.
func (r *run) answering(ctx context.Context, links []publicLink, status int) int {
	n := 0
	for _, l := range links {
		if got, body := r.get(ctx, l.url); got == status && !strings.Contains(string(body), l.text) {
			n++
		}
	}
	return n
}

// signedOut counts the phone apps that must sign in again: they renewed their
// key after the backup was made. From then on each has a key renewed with the
// backup's: that one itself runs out after 15 minutes, which a slow run takes.
func (r *run) signedOut(ctx context.Context) {
	out, renewed := 0, 0
	app := *r.client
	app.app = true
	for _, p := range r.people {
		if p.backup == "" {
			continue
		}
		renewed++
		if status, _ := r.try(ctx, p.token, "GET", "/me", nil); status == http.StatusUnauthorized {
			out++
		}
		p.token = app.do(ctx, "", "POST", "/auth/app/token", obj{"grant": "refresh_token", "refresh_token": p.refresh}).str("access_token")
	}
	r.report.say("lost on the way back: %d of %d phone apps that were used after the upgrade must sign in again", out, renewed)
}

// startsOrRefuses tries the old release on a copy of the upgraded database. It
// must not touch one with migrations it doesn't know. When the upgrade ran
// none, the database is still its own, and it must start.
func (r *run) startsOrRefuses(ctx context.Context, used site, migrated bool) {
	s, err := used.clone(ctx, "rehearsal_same")
	if r.report.failed(err, "copy the used server") {
		return
	}
	defer r.drop(ctx, s)
	srv, err := r.host.spawn(r.oldServer, s)
	if r.report.failed(err, "start the old release") {
		return
	}
	defer srv.kill()
	_, err = srv.healthy(ctx, r.host)
	switch {
	case migrated && err == nil:
		r.report.problem("the old release started on a database with migrations it doesn't know")
	case migrated:
		r.report.check(strings.Contains(err.Error(), "newer than this cadenza-server supports"), "the old release refuses the upgraded database and says why")
	case !r.report.failed(err, "start the old release on a database the upgrade added no migration to"):
		r.report.failed(srv.stop(), "stop the old release")
		r.report.say("ok: the upgrade ran no migration, so the old release starts on the upgraded database")
	}
}

// lostOnTheWayBack says what the old release no longer has.
func (r *run) lostOnTheWayBack(ctx context.Context, b before, used site) {
	rows, err := used.read(ctx)
	if r.report.failed(err, "read the used database") {
		return
	}
	for _, name := range slices.Sorted(maps.Keys(madeByPeople)) {
		added, edited := 0, 0
		for key, is := range rows[name].rows {
			was, ok := b.rows[name].rows[key]
			if !ok {
				added++
			} else if slices.ContainsFunc(b.rows[name].columns, func(c string) bool { return !use.MatchString(c) && !sameValue(was[c], is[c]) }) {
				edited++
			}
		}
		if added+edited > 0 {
			r.report.say("lost on the way back: %s: %d new, %d changed", madeByPeople[name], added, edited)
		}
	}
}

// use are columns that only say when or how often something was used.
var use = regexp.MustCompile(`^last_|_seen_at$|^sign_count$`)

// madeByPeople are the tables whose rows somebody would miss.
var madeByPeople = map[string]string{
	"share_people": "people on shared artifacts", "share_links": "share links",
	"threads": "artifacts", "posts": "versions", "questions": "questions", "replies": "answers and comments", "drafts": "drafts",
	"copies": "public links and sent copies", "machines": "paired computers", "agent_sessions": "agent sessions", "web_sessions": "sign-ins",
	"passkeys": "passkeys", "accounts": "accounts", "grants": "permissions", "devices": "phones for notifications",
}

// compareFiles checks that the upgrade alone keeps every stored file, apart
// from those only copies removed long ago used.
func (r *run) compareFiles(b before, s site) {
	now, err := hashes(s.data())
	if r.report.failed(err, "read the files") {
		return
	}
	gone, other := 0, 0
	for name, hash := range b.files {
		switch is, ok := now[name]; {
		case !ok:
			gone++
		case is != hash:
			other++
			r.report.problem("the file %s has other bytes after the upgrade", name)
		}
	}
	r.report.check(gone == 0 && other == 0, "of %d stored files, %d are gone and %d changed after the upgrade alone", len(b.files), gone, other)
}

// hashes are the files a server stored, without its database and its own scratch files.
func hashes(dir string) (map[string]string, error) {
	out := map[string]string{}
	files := os.DirFS(dir)
	err := fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.Contains(path, "/sha256/") {
			return err
		}
		data, err := fs.ReadFile(files, path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		out[path] = hex.EncodeToString(sum[:])
		return nil
	})
	return out, err
}

// The old release need not know Share. Exercise a backup that does, too.
func (r *run) shareOriginal(ctx context.Context) {
	owner := r.people[1]
	r.original = r.write(ctx, owner, "", "Cùng viết", "Bản chung")
	for i, who := range r.people[2:4] {
		link := r.do(ctx, owner.token, "POST", "/artifacts/"+r.original+"/links", obj{"role": "view", "send_id": "rehearsal-" + who.handle})
		if i == 0 {
			r.shareLink = link.str("id")
		}
		r.do(ctx, who.token, "POST", "/share-links/accept", obj{"token": link.str("address")})
	}
}

// One person leaves and one link is switched off. The others must survive
// this restore, and be reported lost only on the way back to the old release.
func (r *run) restoreOriginal(ctx context.Context, s site) {
	archive, saved := filepath.Join(s.dir, "shared.tar.gz"), filepath.Join(s.dir, "shared.json")
	if _, err := r.host.command(ctx, r.newServer, s, "backup", archive); r.report.failed(err, "back up shared artifacts") {
		return
	}
	srv, _, err := r.host.start(ctx, r.newServer, s)
	if r.report.failed(err, "start to change Share") {
		return
	}
	r.do(ctx, r.people[2].token, "DELETE", "/shared-artifacts/"+r.original, nil)
	r.do(ctx, r.people[1].token, "POST", "/share-links/"+r.shareLink, obj{"on": false})
	if r.report.failed(srv.stop(), "stop after changing Share") {
		return
	}
	for _, args := range [][]string{{"open-links", "save", saved}, {"restore", archive, "--force"}, {"open-links", "close", saved}, {"open-links", "check", saved}} {
		out, err := r.host.command(ctx, r.newServer, s, args...)
		if r.report.failed(err, "restore shared artifacts: "+strings.Join(args[:2], " ")) {
			return
		}
		switch args[1] {
		case "close":
			changes := out.list("shares")
			closed := slices.ContainsFunc(changes, func(c obj) bool { return c.str("link") == r.shareLink })
			r.report.check(out.num("people_removed") == 1 && len(changes) == 2 && closed,
				"restore removes the person who left and closes the share link that was switched off")
		case "check":
			r.report.check(len(out.list("shares"))+len(out.list("missing_shares")) == 0, "the other person and share link stayed")
		}
	}
}

func (r *run) checkLostShares(listed obj) {
	if r.original == "" {
		return
	}
	var people, links int
	for _, item := range listed.list("missing_shares") {
		if item.str("artifact") != r.original {
			continue
		}
		if item.str("person") != "" {
			people++
		}
		if item.str("link") != "" {
			links++
		}
	}
	r.report.check(people == 1 && links == 1, "the older backup loses the remaining person and share link (people: %d, links: %d)", people, links)
}
