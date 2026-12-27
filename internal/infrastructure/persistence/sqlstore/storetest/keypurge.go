package storetest

import (
	"context"
	"database/sql"
	"math/rand/v2"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// KeyPurge runs what a server does about keys besides answering calls, on
// stores made by open, which are empty. It also hands out their database.
func KeyPurge(t *testing.T, open func(t *testing.T) (KeyStore, *sql.DB)) {
	for name, fn := range map[string]func(*keyWorld, *sql.DB){
		"HistoryStaysAMonth":        purgeHistory,
		"UnfetchedKeysGo":           purgeUnfetched,
		"InUse":                     purgeInUse,
		"BeforeTheDeadline":         purgeBeforeTheDeadline,
		"NothingComesBack":          purgeNothingComesBack,
		"AccountDeletedMeanwhile":   purgeDeletedAccount,
		"DamagedComputer":           purgeDamagedComputer,
		"StorageFails":              purgeStorageFails,
		"StartSwitchedOff":          startSwitchedOff,
		"StartSwitchedOffKeepsEnds": startSwitchedOffKeepsEnds,
		"StartSwitchedOn":           startSwitchedOn,
		"RaceOfPurgeAndEverything":  purgeRace,
		"TheTimeGiven":              purgeTheTimeGiven,
		"AStartDeletesNothing":      startDeletesNothing,
	} {
		t.Run(name, func(t *testing.T) {
			s, db := open(t)
			fn(newKeyWorld(t, s), db)
		})
	}
}

var openKeyStates = []keydomain.RequestState{keydomain.RequestWaiting, keydomain.RequestSent, keydomain.RequestLive, keydomain.RequestStopping}

const month = 30 * 24 * time.Hour

// another is w on one more computer of its account.
func (w *keyWorld) another() *keyWorld {
	w.Helper()
	c := *w
	c.agent.MachineID, c.agent.SessionID = kernel.NewID("m"), kernel.NewID("s")
	liveSession(w.T, w.store, c.agent.MachineID, c.agent.SessionID)
	return c.allowed()
}

func (w *keyWorld) purge(want int) {
	w.Helper()
	if n, err := w.svc.Purge(w.ctx, w.clock.Now()); err != nil || n != want {
		w.Errorf("purge: %d deleted, %v, want %d", n, err, want)
	}
}

// stored is a request as it is stored, which no call settled on the way. It
// holds sealed bytes only while it is sent.
func (w *keyWorld) stored(id string, state keydomain.RequestState, result string, missing bool) *keydomain.Request {
	w.Helper()
	q, err := w.store.Keys().KeyRequest(w.ctx, owner, id)
	must(w.T, err)
	if q.State != state || q.Result != result || q.LastReportMissing != missing {
		w.Errorf("stored: %s %q, missing %t; want %s %q, missing %t", q.State, q.Result, q.LastReportMissing, state, result, missing)
	}
	w.sealedOnlyInSent(id)
	return q
}

func (w *keyWorld) gone(id string) {
	w.Helper()
	if _, err := w.store.Keys().KeyRequest(w.ctx, owner, id); !kernel.Is(err, kernel.KindNotFound) {
		w.Errorf("request %s is still there: %v", id, err)
	}
}

// What is over stays for 30 days, to the millisecond. The computer stays.
func purgeHistory(w *keyWorld, _ *sql.DB) {
	w.allowed()
	end := func() string {
		id := w.at(keydomain.RequestLive)
		_, err := w.end(id, 1, 200, keywire.EndExit)
		must(w.T, err)
		return id
	}
	old := end()
	w.pass(time.Millisecond)
	next := end()
	w.remove()
	w.pass(month - time.Millisecond)
	w.purge(0)
	w.stored(old, keydomain.RequestClosed, "exit", false)
	w.pass(time.Millisecond)
	w.purge(1)
	w.gone(old)
	w.stored(next, keydomain.RequestClosed, "exit", false)
	w.pass(time.Millisecond)
	w.purge(1)
	w.gone(next)
	if h := w.helperRow(); h.State != "removed" || h.Round != 2 {
		w.Errorf("the computer after its history went: %+v", h)
	}
}

// A sealed key that nobody fetches doesn't wait for a call to be deleted.
func purgeUnfetched(w *keyWorld, _ *sql.DB) {
	expired, waiting := w.allowed(), w.another()
	unfetched, unanswered := expired.at(keydomain.RequestSent), waiting.at(keydomain.RequestWaiting)
	w.pass(10 * time.Minute)
	w.purge(0)
	w.stored(unfetched, keydomain.RequestClosed, "expired", false)
	w.stored(unanswered, keydomain.RequestClosed, "expired", false)
	_, err := waiting.tryAsk() // the computer waits as after any other call
	w.refused("asking after nobody answered", err, kernel.KindRateLimited, kernel.ReasonTooMany)
	ended := expired.at(keydomain.RequestSent)
	_, err = w.store.Access().RevokeAgentSession(w.ctx, owner, expired.agent.SessionID, w.clock.Now())
	must(w.T, err)
	w.purge(0)
	w.stored(ended, keydomain.RequestClosed, "cancelled", false)
}

// A key in use is to be stopped at the deadline, and is over a minute later,
// by the server's own clock. Its month starts then, however late that is.
func purgeInUse(w *keyWorld, _ *sql.DB) {
	id := w.allowed().at(keydomain.RequestLive)
	if _, err := w.svc.Purge(w.ctx, w.clock.Now().Add(time.Hour)); err != nil {
		w.Error(err)
	}
	w.stored(id, keydomain.RequestLive, "", false)
	w.pass(10 * time.Minute)
	w.purge(0)
	w.stored(id, keydomain.RequestStopping, "", false)
	w.pass(2 * month)
	w.purge(0)
	w.stored(id, keydomain.RequestClosed, "unconfirmed", true)
	w.pass(month + time.Millisecond)
	w.purge(1)
	w.gone(id)
}

func purgeBeforeTheDeadline(w *keyWorld, _ *sql.DB) {
	ids := map[keydomain.RequestState]string{}
	for i, state := range openKeyStates {
		c := w
		if i > 0 {
			c = w.another()
		} else {
			w.allowed()
		}
		ids[state] = c.at(state)
	}
	w.pass(10*time.Minute - time.Second)
	w.purge(0)
	for state, id := range ids {
		w.stored(id, state, "", false)
	}
	if got, err := w.check(ids[keydomain.RequestSent], 0, 0); err != nil || got.Sealed != w.sealed {
		w.Errorf("the check after a purge: %s with %d letters, %v", got.State, len(got.Sealed), err)
	}
}

// Allowing a computer again brings nothing back, whether a purge came between
// or not.
func purgeNothingComesBack(w *keyWorld, _ *sql.DB) {
	w.allowed()
	round := 1
	for state, want := range map[keydomain.RequestState]struct {
		state   keydomain.RequestState
		result  string
		missing bool
	}{
		keydomain.RequestSent: {keydomain.RequestClosed, "cancelled", false},
		keydomain.RequestLive: {keydomain.RequestStopping, "", false},
	} {
		for _, purged := range []bool{false, true} {
			purge := func() {
				if purged {
					w.purge(0)
				}
			}
			id := w.at(state)
			_, err := w.block()
			must(w.T, err)
			round++
			purge()
			must(w.T, w.approve(round, true))
			w.purge(0)
			w.stored(id, want.state, want.result, want.missing)
			w.remove()
			round++
			purge()
			_, err = w.pair(w.helper)
			must(w.T, err)
			must(w.T, w.approve(round, false))
			w.purge(0)
			w.stored(id, want.state, want.result, want.missing)
			if want.state == keydomain.RequestStopping {
				_, err = w.end(id, 1, 200, keywire.EndStop)
				must(w.T, err)
			}
		}
	}
}

// hookedKeys runs before each transaction what a test wants to happen there.
type hookedKeys struct {
	keyuse.Store
	tx func()
}

func (h hookedKeys) InTx(ctx context.Context, fn func(keyuse.Repo) error) error {
	h.tx()
	return h.Store.InTx(ctx, fn)
}

// An account that is deleted after a purge listed its computer is no error,
// and the purge writes nothing for it.
func purgeDeletedAccount(w *keyWorld, db *sql.DB) {
	must(w.T, w.store.Account().CreateAccount(w.ctx, &account.Account{ID: owner, Email: "lan@example.com", Role: account.RoleMember, CreatedAt: t0}))
	w.allowed().at(keydomain.RequestSent)
	txs := 0
	svc := keyuse.NewService(keyuse.Deps{Store: hookedKeys{w.store.Keys(), func() {
		if txs++; txs == 2 { // the first lists the computers
			del := account.Deletion{Owner: owner, Email: "lan@example.com", Role: account.RoleMember, Actor: owner}
			del.Log.ID, del.Log.At = "al_keys", t0
			_, err := w.store.Archive().DeleteAccount(w.ctx, del)
			must(w.T, err)
		}
	}}, Clock: w.clock, Server: keyServer})
	w.pass(time.Hour)
	if n, err := svc.Purge(w.ctx, w.clock.Now()); err != nil || n != 0 || txs != 3 {
		w.Errorf("purge: %d deleted, %v, in %d transactions", n, err, txs)
	}
	for _, table := range []string{"request_locks", "key_helpers", "key_requests"} {
		var n int
		must(w.T, db.QueryRowContext(w.ctx, `SELECT COUNT(*) FROM `+table).Scan(&n))
		if n != 0 {
			w.Errorf("%d rows in %s after its account was deleted", n, table)
		}
	}
}

// A computer whose rows are damaged is reported and holds up no other one.
// Switched off, its request is closed like every other.
func purgeDamagedComputer(w *keyWorld, db *sql.DB) {
	w.allowed()
	bad, good := w.at(keydomain.RequestSent), w.another().at(keydomain.RequestSent)
	if _, err := db.ExecContext(w.ctx, `DELETE FROM key_helpers WHERE machine_id = $1`, w.agent.MachineID); err != nil {
		w.Fatal(err)
	}
	w.pass(time.Hour)
	if _, err := w.svc.Purge(w.ctx, w.clock.Now()); !kernel.Is(err, kernel.KindInternal) {
		w.Errorf("purge with a damaged computer: %v", err)
	}
	w.stored(good, keydomain.RequestClosed, "expired", false)
	w.stored(bad, keydomain.RequestSent, "", false)
	must(w.T, w.svc.Reconcile(w.ctx, w.clock.Now(), false))
	w.stored(bad, keydomain.RequestClosed, "off", false)
}

// What storage can't do is an error of the call that needed it.
func purgeStorageFails(w *keyWorld, db *sql.DB) {
	id := w.allowed().at(keydomain.RequestLive)
	_, err := w.end(id, 1, 200, keywire.EndExit)
	must(w.T, err)
	w.pass(month + time.Millisecond)
	fails := func(what string, call func(r keyuse.PurgeRepo) error) {
		w.Helper()
		err := w.store.Keys().InTx(w.ctx, func(r keyuse.Repo) error { return call(r.(keyuse.PurgeRepo)) })
		if !kernel.Is(err, kernel.KindInternal) {
			w.Errorf("%s: %v, want an error", what, err)
		}
	}
	exec := func(query string) {
		w.Helper()
		_, err := db.ExecContext(w.ctx, query)
		must(w.T, err)
	}
	// A view can be read, and one like this can't be written.
	exec(`ALTER TABLE key_requests RENAME TO kept_requests`)
	exec(`CREATE VIEW key_requests AS SELECT DISTINCT * FROM kept_requests`)
	fails("closing", func(r keyuse.PurgeRepo) error { return r.CloseOpenKeyRequests(w.ctx, "off", w.clock.Now()) })
	fails("deleting", func(r keyuse.PurgeRepo) error { _, err := r.DeleteClosedKeyRequests(w.ctx, w.clock.Now()); return err })
	exec(`DROP VIEW key_requests`)
	fails("counting", func(r keyuse.PurgeRepo) error { _, err := r.DeleteClosedKeyRequests(w.ctx, w.clock.Now()); return err })
	fails("listing", func(r keyuse.PurgeRepo) error { _, err := r.ComputersWithOpenKeyRequests(w.ctx); return err })
}

// Switched off, on and off again from each state, before the deadline and
// after it: nothing is open, no sealed key is left and nothing comes back.
func startSwitchedOff(w *keyWorld, _ *sql.DB) {
	w.allowed()
	for _, late := range []time.Duration{0, 10 * time.Minute, 2 * time.Hour} {
		for _, state := range openKeyStates {
			missing := state == keydomain.RequestLive || state == keydomain.RequestStopping
			id := w.at(state)
			w.pass(late)
			off := w.clock.Now()
			must(w.T, w.svc.Reconcile(w.ctx, off, false))
			for _, on := range []bool{true, false, true} {
				if q := w.stored(id, keydomain.RequestClosed, "off", missing); !q.ClosedAt.Equal(off) {
					w.Errorf("closed at %v, want %v", q.ClosedAt, off)
				}
				w.pass(time.Second)
				must(w.T, w.svc.Reconcile(w.ctx, w.clock.Now(), on))
			}
			w.purge(0)
			w.stands(id, "closed", "off", missing)
			if got, err := w.check(id, 5, 200); err != nil || got != (keywire.State{State: "closed", Result: "off"}) {
				w.Errorf("from %s: a check after it: %+v, %v", state, got, err)
			}
			if got := w.stands(id, "closed", "off", missing); got.Uses != 0 {
				w.Errorf("from %s: a check after it counted", state)
			}
		}
	}
	if h := w.helperRow(); h.State != "approved" || h.Round != 1 {
		w.Errorf("the computer after switching off: %+v", h)
	}
}

// Switching off leaves alone how a request ended before, and keeps the last
// count it heard of one in use.
func startSwitchedOffKeepsEnds(w *keyWorld, _ *sql.DB) {
	ended := w.allowed().at(keydomain.RequestLive)
	_, err := w.end(ended, 3, 200, keywire.EndExit)
	must(w.T, err)
	live := w.at(keydomain.RequestLive)
	_, err = w.check(live, 2, 404)
	must(w.T, err)
	was := w.stored(ended, keydomain.RequestClosed, "exit", false)
	w.pass(time.Minute)
	must(w.T, w.svc.Reconcile(w.ctx, w.clock.Now(), false))
	if q := w.stored(ended, keydomain.RequestClosed, "exit", false); q.Uses != 3 || q.Status != 200 || !q.ClosedAt.Equal(was.ClosedAt) {
		w.Errorf("the request that was over: %d uses, last reply %d, closed %v", q.Uses, q.Status, q.ClosedAt)
	}
	if q := w.stored(live, keydomain.RequestClosed, "off", true); q.Uses != 2 || q.Status != 404 {
		w.Errorf("the request in use: %d uses, last reply %d", q.Uses, q.Status)
	}
}

// A start with keys switched on closes only what is due.
func startSwitchedOn(w *keyWorld, _ *sql.DB) {
	w.allowed()
	on := func() {
		w.Helper()
		must(w.T, w.svc.Reconcile(w.ctx, w.clock.Now(), true))
	}
	for state, after := range map[keydomain.RequestState]struct {
		result  string
		missing bool
	}{
		keydomain.RequestWaiting:  {"expired", false},
		keydomain.RequestSent:     {"expired", false},
		keydomain.RequestLive:     {"unconfirmed", true},
		keydomain.RequestStopping: {"unconfirmed", true},
	} {
		id := w.at(state)
		on()
		w.stored(id, state, "", false)
		w.pass(11 * time.Minute)
		on()
		w.stored(id, keydomain.RequestClosed, after.result, after.missing)
		w.pass(31 * time.Minute) // nobody answered: the computer has to wait
	}
}

// Purges run while everything else happens to a request, from each state. The
// sealed key goes out at most once, and one result stays.
func purgeRace(w *keyWorld, _ *sql.DB) {
	w.allowed()
	for _, state := range openKeyStates {
		for range 3 {
			id := w.at(state)
			w.pass(10*time.Minute - time.Second)
			var fetched atomic.Int32
			acts := []func() error{
				func() error { _, err := w.svc.Purge(w.ctx, w.clock.Now()); return err },
				func() error { return w.svc.Reconcile(w.ctx, w.clock.Now(), true) },
				func() error { w.pass(100 * time.Millisecond); return nil }, // past the deadline on the way
				func() error { _, err := w.answer(id); return err },
				func() error { _, err := w.svc.Stop(w.ctx, owner, id); return err },
				func() error { _, err := w.end(id, 1, 200, keywire.EndExit); return err },
				func() error {
					got, err := w.check(id, 0, 0)
					if got.Sealed != "" {
						fetched.Add(1)
					}
					return err
				},
			}
			order := rand.Perm(raceCalls) //nolint:gosec // any order will do
			parallel(func(i int) {
				act := order[i] % len(acts)
				if err := acts[act](); err != nil && (act < 2 || kernel.Is(err, kernel.KindInternal)) {
					w.Errorf("act %d: %v", act, err)
				}
			})
			q, err := w.store.Keys().KeyRequest(w.ctx, owner, id)
			must(w.T, err)
			if q.State != keydomain.RequestClosed || q.Result == "" || q.Sealed != "" || fetched.Load() > 1 {
				w.Errorf("from %s: %s %q with %d sealed letters, fetched %d times", state, q.State, q.Result, len(q.Sealed), fetched.Load())
			}
			w.purge(0)
			w.stored(id, keydomain.RequestClosed, q.Result, q.LastReportMissing)
			w.pass(31 * time.Minute)
		}
	}
}

// The month is counted from the time a purge is given, and a start with keys
// off closes at the time it is given. The service's own clock only settles.
func purgeTheTimeGiven(w *keyWorld, _ *sql.DB) {
	id := w.allowed().at(keydomain.RequestLive)
	_, err := w.end(id, 1, 200, keywire.EndExit)
	must(w.T, err)
	if n, err := w.svc.Purge(w.ctx, w.clock.Now().Add(month)); err != nil || n != 0 {
		w.Errorf("a purge given a month later: %d deleted, %v, want 0", n, err)
	}
	w.stored(id, keydomain.RequestClosed, "exit", false)
	if n, err := w.svc.Purge(w.ctx, w.clock.Now().Add(month+time.Millisecond)); err != nil || n != 1 {
		w.Errorf("a purge given a month and a millisecond later: %d deleted, %v, want 1", n, err)
	}
	w.gone(id)
	open, at := w.at(keydomain.RequestSent), w.clock.Now().Add(-time.Hour)
	must(w.T, w.svc.Reconcile(w.ctx, at, false))
	if q := w.stored(open, keydomain.RequestClosed, "off", false); !q.ClosedAt.Equal(at) {
		w.Errorf("closed at %v, want the time given, %v", q.ClosedAt, at)
	}
}

// A start deletes nothing, with keys on or off, however old it is: history
// stays until a purge.
func startDeletesNothing(w *keyWorld, _ *sql.DB) {
	old := w.allowed().at(keydomain.RequestLive)
	_, err := w.end(old, 1, 200, keywire.EndExit)
	must(w.T, err)
	w.pass(2 * month)
	for _, on := range []bool{true, false, true} {
		must(w.T, w.svc.Reconcile(w.ctx, w.clock.Now(), on))
		w.stored(old, keydomain.RequestClosed, "exit", false)
	}
	w.purge(1)
	w.gone(old)
}
