package app

// What stays of requests for keys when a server restarts, is switched off,
// purges, is restored from a backup or loses an account.

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/backup"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

var openKeyStates = []string{"waiting", "sent", "live", "stopping"}

// atEach is a request in every open state, each of a computer of its own.
func (r *keysRun) atEach(owner string, seed byte) map[string]*keysAsk {
	r.Helper()
	out := map[string]*keysAsk{}
	for i, state := range openKeyStates {
		out[state] = r.at(r.allowed(owner, fmt.Sprintf("%s %d", state, seed), seed+byte(i)), state)
	}
	return out
}

// closedAs checks a request that was open in state when something closed it:
// for its owner, for its helper, and in the database.
func (r *keysRun) closedAs(a *keysAsk, state, result string) {
	r.Helper()
	missing := state == "live" || state == "stopping"
	got := r.row(a)
	if got.State != "closed" || got.Result != result || got.LastReportMissing != missing {
		r.Errorf("%s: closed as %s %q, last report missing %v; want %q, %v", state, got.State, got.Result, got.LastReportMissing, result, missing)
	}
	if s := r.check(a, 5, 200); s != (keywire.State{State: "closed", Result: result}) {
		r.Errorf("%s: the helper hears %s %q with %d sealed letters", state, s.State, s.Result, len(s.Sealed))
	}
	r.end(a, 9, 500)
	if again := r.row(a); again != got {
		r.Errorf("%s: a late end changed %+v to %+v", state, got, again)
	}
}

// A server that restarts goes on where it was: each request stands as before,
// and the key that waited is handed out once.
func TestAgentKeysGoOnAfterARestart(t *testing.T) {
	onKeysDatabases(t, func(t *testing.T, p *keysPlace) {
		r := p.run("on")
		all := r.atEach(r.device(), 20)
		before := map[string]spec.KeyRequestRow{}
		for state, a := range all {
			before[state] = r.row(a)
		}
		r.stop()
		r = p.run("on")
		for state, a := range all {
			if got := r.row(a); got != before[state] {
				t.Errorf("%s: %+v after the restart, before it %+v", state, got, before[state])
			}
		}
		sent := all["sent"]
		if got := r.opened(sent, r.check(sent, 0, 0)); got != madeUpKey {
			t.Errorf("after the restart the helper opened %q", got)
		}
		if s := r.check(sent, 0, 0); s.State != "live" || s.Sealed != "" {
			t.Errorf("the second check: %s with %d sealed letters", s.State, len(s.Sealed))
		}
		waiting := all["waiting"]
		r.must("POST", "/api/v1/key-requests/"+waiting.id+"/answer", waiting.person, r.answer(waiting), nil)
		if got := r.opened(waiting, r.check(waiting, 0, 0)); got != madeUpKey {
			t.Errorf("answered after the restart, the helper opened %q", got)
		}
		for state, reason := range map[string]string{"live": "exit", "stopping": "exit"} {
			if s := r.end(all[state], 3, 200); s.State != "closed" || s.Result != reason {
				t.Errorf("%s ended as %+v", state, s)
			}
		}
	})
}

// On, off and on again: what was open is closed, with nothing left to open,
// and stays closed. A computer needs no new pairing. One request in each state
// is past its deadline by then.
func TestAgentKeysOnOffOn(t *testing.T) {
	onKeysDatabases(t, func(t *testing.T, p *keysPlace) {
		r := p.run("on")
		owner := r.device()
		early, late := r.atEach(owner, 30), r.atEach(owner, 40)
		r.stop()
		db := p.sql()
		for _, a := range late {
			p.exec(db, fmt.Sprintf(`UPDATE key_requests SET deadline_at = %d WHERE id = '%s'`, time.Now().Add(-time.Second).UnixMilli(), a.id))
		}

		r = p.run("off")
		for _, a := range early {
			if code, _ := r.call("GET", "/api/v1/key-requests/"+a.id, owner, nil); code != http.StatusNotFound {
				t.Errorf("off, a request is still found: %d", code)
			}
		}
		if n := p.count(db, "key_requests WHERE state <> 'closed' OR result <> 'off' OR sealed IS NOT NULL"); n != 0 {
			t.Errorf("off, %d requests are not closed as off, or keep a sealed key", n)
		}
		if n := p.count(db, "key_helpers WHERE state = 'approved'"); n != 8 {
			t.Errorf("off, %d computers are still allowed, want all 8", n)
		}
		r.stop()

		r = p.run("on")
		for _, all := range []map[string]*keysAsk{early, late} {
			for state, a := range all {
				r.closedAs(a, state, "off")
			}
		}
		r.at(early["live"].keysComputer, "live")
	})
}

// The purge of a running server deletes what was over for 30 days, and no
// server deletes it while the switch is off.
func TestAgentKeysPurgedByARunningServer(t *testing.T) {
	onKeysDatabases(t, func(t *testing.T, p *keysPlace) {
		r := p.run("on")
		c := r.allowed(r.device(), "Studio", 50)
		old, young := r.at(c, "live"), (*keysAsk)(nil)
		r.end(old, 2, 200)
		young = r.at(c, "live")
		r.end(young, 2, 200)
		r.stop()
		db := p.sql()
		for a, days := range map[*keysAsk]int{old: 31, young: 29} {
			p.exec(db, fmt.Sprintf(`UPDATE key_requests SET closed_at = %d WHERE id = '%s'`, time.Now().AddDate(0, 0, -days).UnixMilli(), a.id))
		}

		off := p.run("off")
		off.call("GET", "/api/v1/version", "", nil)
		off.stop()
		if n := p.count(db, "key_requests"); n != 2 {
			t.Errorf("off, %d requests are left of 2", n)
		}
		r = p.run("on")
		p.eventually("the purge", func() bool { return p.count(db, "key_requests") == 1 })
		if got := r.row(young); got.State != "closed" {
			t.Errorf("the request of 29 days: %+v", got)
		}
		if code, _ := r.call("GET", "/api/v1/key-requests/"+old.id, old.person, nil); code != http.StatusNotFound {
			t.Errorf("the request of 31 days: %d", code)
		}
	})
}

// A backup taken while requests are open, restored before their deadline: the
// restored server says that they are over, and the old one goes on.
func TestAgentKeysAfterARestore(t *testing.T) {
	onKeysDatabases(t, func(t *testing.T, p *keysPlace) {
		r := p.run("on")
		all := r.atEach(r.device(), 60)
		file := filepath.Join(t.TempDir(), "cadenza.backup.tar.gz")
		if _, err := backup.Create(t.Context(), backup.Target{Database: p.database, BlobDir: r.s.cfg.BlobDir(), WorkDir: t.TempDir()}, file, "test"); err != nil {
			t.Fatal(err)
		}
		to := newKeysPlace(t, os.Getenv("CADENZA_TEST_POSTGRES"))
		if !p.postgres {
			to = newKeysPlace(t, "")
			if err := os.Remove(filepath.Join(to.dir, "cadenza.db")); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := backup.Restore(t.Context(), backup.Target{Database: to.database, BlobDir: filepath.Join(to.dir, "blobs"), WorkDir: t.TempDir()}, file, false); err != nil {
			t.Fatal(err)
		}
		if n := to.count(to.sql(), "key_requests WHERE state <> 'closed' OR sealed IS NOT NULL"); n != 0 {
			t.Errorf("%d requests of the restored copy are open or keep a sealed key before any server used it", n)
		}
		restored := to.run("on")
		for state, a := range all {
			restored.closedAs(a, state, "restored")
			if got := r.row(a); got.State != state {
				t.Errorf("%s: on the old server the request is now %+v", state, got)
			}
		}
	})
}

// member is somebody else's account on the server.
func (r *keysRun) member(email string) string {
	r.Helper()
	a, err := r.s.accounts.Create(r.Context(), account.NewAccount{Email: email, Name: email, Role: account.RoleMember})
	if err != nil {
		r.Fatal(err)
	}
	g, err := r.s.signinSvc.Open(r.Context(), access.Client{UserAgent: "test"}, a.ID, access.MethodEmail)
	if err != nil {
		r.Fatal(err)
	}
	return g.Token
}

// An export names no request or helper. Deleting the account deletes both
// while a key is in use, and touches nobody else's.
func TestAgentKeysGoWithTheirAccount(t *testing.T) {
	onKeysDatabases(t, func(t *testing.T, p *keysPlace) {
		r := p.run("on")
		owners := r.at(r.allowed(r.device(), "Studio", 70), "live")
		mai := r.member("mai@example.com")
		all := r.atEach(mai, 71)

		_, export := r.call("GET", "/api/v1/account/export", mai, nil)
		z, err := zip.NewReader(bytes.NewReader(export), int64(len(export)))
		if err != nil {
			t.Fatalf("%v: %.200s", err, export)
		}
		for _, f := range z.File {
			body := readZip(t, f)
			for state, a := range all {
				if bytes.Contains(body, []byte(a.id)) || bytes.Contains(body, []byte(a.helper.ID())) {
					t.Errorf("%s of the export names the %s request or its helper", f.Name, state)
				}
			}
		}

		r.must("POST", "/api/v1/account/delete", mai, spec.AccountDeleteInput{Confirm: "mai@example.com"}, nil)
		db := p.sql()
		if h, q := p.count(db, "key_helpers"), p.count(db, "key_requests"); h != 1 || q != 1 {
			t.Errorf("%d helpers and %d requests are left, want the owner's own", h, q)
		}
		for state, a := range all {
			if code, body := r.call("POST", "/api/v1/key-requests/"+a.id+"/check", "", a.says(keywire.OpCheck, 3, 200, "")); code != http.StatusNotFound {
				t.Errorf("%s: the helper of a deleted account hears %d %s", state, code, body)
			}
		}
		if s := r.check(owners, 3, 200); s.State != "live" {
			t.Errorf("the owner's own request is %+v", s)
		}
	})
}

func readZip(t *testing.T, f *zip.File) []byte {
	t.Helper()
	in, err := f.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	body, err := io.ReadAll(in)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// After a whole request neither the log nor a file of the server holds the
// key, and the log has nothing of the request, the answer or a sign-in.
func TestAgentKeysLeaveNoSecretBehind(t *testing.T) {
	onKeysDatabases(t, func(t *testing.T, p *keysPlace) {
		r := p.run("on")
		owner := r.device()
		c := r.allowed(owner, "Studio", 80)
		a := r.ask(c)
		answer := r.answer(a)
		r.must("POST", "/api/v1/key-requests/"+a.id+"/answer", owner, answer, nil)
		if got := r.opened(a, r.check(a, 0, 0)); got != madeUpKey {
			t.Fatalf("the helper opened %q", got)
		}
		r.end(a, 1, 200)
		r.stop()
		db := p.sql()
		if n := p.count(db, "key_requests WHERE sealed IS NOT NULL"); n != 0 {
			t.Errorf("%d sealed keys are left", n)
		}
		for what, words := range map[string]string{"the key": madeUpKey, "the sealed key": answer.Sealed, "the request": a.body, "its signature": a.sig,
			"the agent's words": "secret task", "the reason": "private reason", "the address": "npmjs", "a sign-in": owner, "the agent's session": c.agent} {
			if strings.Contains(p.log.String(), words) {
				t.Errorf("the log has %s", what)
			}
		}
		files := os.DirFS(p.dir)
		err := fs.WalkDir(files, ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			body, err := fs.ReadFile(files, path)
			if bytes.Contains(body, []byte(madeUpKey)) {
				t.Errorf("%s has the key", d.Name())
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

// Loops for keys may use the storage until they return: the server closes it
// only after them.
func TestAgentKeyLoopsEndBeforeTheStorageCloses(t *testing.T) {
	onKeysDatabases(t, func(t *testing.T, p *keysPlace) {
		started := make(chan struct{})
		var after error
		ended, early := false, false
		var r *keysRun
		loop := func(ctx context.Context) {
			close(started)
			<-ctx.Done()
			select {
			case <-r.ran:
				early = true
			case <-time.After(300 * time.Millisecond): // a server that waits only ends after this
			}
			after = r.s.store.Ping(context.WithoutCancel(ctx))
			ended = true
		}
		serve := make(chan struct{})
		r = p.run("on", func(o *options) {
			o.keys = &keyParts{jobs: keyJobs{Reconcile: func(context.Context, bool) error { <-serve; return nil },
				Loops: []func(context.Context){loop}}}
		})
		close(serve)
		<-started
		r.stop()
		if !ended || early || after != nil {
			t.Errorf("the loop ended: %v; the server ended before it: %v; the storage meanwhile: %v", ended, early, after)
		}
	})
}
