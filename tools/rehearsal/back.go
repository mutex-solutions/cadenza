package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
)

// wayBack goes back to the old release after people used the new one: the
// database from the dump made before, the files as they are now.
func (r *run) wayBack(ctx context.Context, b before, used site) {
	r.refused(ctx, used)
	s, err := newSite(ctx, r.dir, "rehearsal_back", r.pg)
	if r.report.failed(err, "make a place to go back to") {
		return
	}
	defer r.drop(ctx, s)
	if r.report.failed(copyTree(used.data(), s.data()), "copy the files") {
		return
	}
	if s.pg != nil {
		err = s.restore(ctx, b.dump)
	} else {
		err = replaceDatabase(b.site, s)
	}
	if r.report.failed(err, "restore the backup") {
		return
	}
	srv, took, err := r.host.start(ctx, r.oldServer, s)
	if r.report.failed(err, "start the old release on the restored backup") {
		return
	}
	r.report.say("ok: the old release starts on the restored backup (%s)", took.Round(1e6))
	if _, body := r.get(ctx, r.closed.url); strings.Contains(string(body), r.closed.text) {
		r.report.say("lost on the way back: a public link removed after the upgrade is open again, until its owner removes it again")
	}
	r.signedOut(ctx)
	r.notes = b.notes
	seen := r.look(ctx)
	r.report.differences(compareAnswers(b.seen, seen), backRules)
	r.report.failed(srv.stop(), "stop the old release")
	r.lostOnTheWayBack(ctx, b, used)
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

func replaceDatabase(from, to site) error {
	for _, end := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(to.file() + end); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return copyFile(from.file(), to.file())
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
