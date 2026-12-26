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
// the steps of docs/maintainers/hosted-runbook.md ("Going back"): save which
// links are open, restore the backup in place, close again what was closed
// since, and only then let people in.
func (r *run) wayBack(ctx context.Context, b before, used site) {
	r.refused(ctx, used)
	s, err := used.clone(ctx, "rehearsal_back")
	if r.report.failed(err, "copy the used server") {
		return
	}
	defer r.drop(ctx, s)
	saved := filepath.Join(s.dir, "open-links.json")
	if _, err := r.host.command(ctx, r.newServer, s, "open-links", "save", saved); r.report.failed(err, "save which links are open") {
		return
	}
	if _, err := r.host.command(ctx, r.oldServer, s, "restore", b.archive, "--force"); r.report.failed(err, "restore the backup with the old release") {
		return
	}
	srv, took, err := r.host.start(ctx, r.oldServer, s)
	if r.report.failed(err, "start the old release on the restored backup") {
		return
	}
	r.report.say("ok: the old release restores its backup in place and starts on it (%s)", took.Round(1e6))
	r.report.say("to know: of %d public links removed or taken down after the backup, %d are open again until they are closed", len(r.closed), r.showing(ctx, r.closed))
	r.signedOut(ctx)
	r.notes = b.notes
	seen := r.look(ctx)
	r.report.differences(compareAnswers(b.seen, seen), backRules)
	r.report.failed(srv.stop(), "stop the old release")
	r.closeAgain(ctx, s, saved)
	r.lostOnTheWayBack(ctx, b, used)
}

// closeAgain closes what the restore opened, with the new release's program
// on the old release's database, and looks at every link again.
func (r *run) closeAgain(ctx context.Context, s site, saved string) {
	listed, err := r.host.command(ctx, r.newServer, s, "open-links", "check", saved)
	if r.report.failed(err, "list what the restore opened again") {
		return
	}
	r.report.check(len(listed.list("links")) >= len(r.closed), "open-links check lists %d links that are open again, and %d that show an older text", len(listed.list("links")), len(listed.list("older")))
	if _, err := r.host.command(ctx, r.newServer, s, "open-links", "close", saved); r.report.failed(err, "close them again") {
		return
	}
	srv, _, err := r.host.start(ctx, r.oldServer, s)
	if r.report.failed(err, "start the old release after closing links") {
		return
	}
	r.report.check(len(r.closed) > 0 && r.showing(ctx, r.closed) == 0, "after open-links close none of the %d links that were closed after the backup is open", len(r.closed))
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
		if _, body := r.get(ctx, l.url); strings.Contains(string(body), l.text) {
			n++
		}
	}
	return n
}

// signedOut counts the phone apps that must sign in again: they renewed their
// key after the backup was made. From then on it uses the keys the backup knows.
func (r *run) signedOut(ctx context.Context) {
	out, renewed := 0, 0
	for _, p := range r.people {
		if p.backup == "" {
			continue
		}
		renewed++
		if status, _ := r.try(ctx, p.token, "GET", "/me", nil); status == http.StatusUnauthorized {
			out++
		}
		p.token = p.backup
	}
	r.report.say("lost on the way back: %d of %d phone apps that were used after the upgrade must sign in again", out, renewed)
}

// refused checks that the old release does not touch a database that is too new.
func (r *run) refused(ctx context.Context, used site) {
	srv, err := r.host.spawn(r.oldServer, used)
	if r.report.failed(err, "start the old release") {
		return
	}
	if _, err = srv.healthy(ctx, r.host); err == nil {
		srv.kill()
		r.report.problem("the old release started on the upgraded database")
		return
	}
	r.report.check(strings.Contains(err.Error(), "newer than this cadenza-server supports"), "the old release refuses the upgraded database and says why")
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
