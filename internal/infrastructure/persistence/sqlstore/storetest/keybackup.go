package storetest

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// KeyBackup checks, through the calls about keys, what a backup taken while
// requests are open leaves of them. backup takes one of src and an ordinary
// start follows; restore hands out the store restored from it. All of it
// happens before the deadline, with the sessions still live.
func KeyBackup(t *testing.T, src KeyStore, backup func(), restore func() KeyStore) {
	w := newKeyWorld(t, src).allowed()
	computers := map[keydomain.RequestState]*keyWorld{}
	ids := map[keydomain.RequestState]string{}
	for _, state := range openKeyStates {
		computers[state] = w.another()
		ids[state] = computers[state].at(state, keywire.Hour)
	}
	live := ids[keydomain.RequestLive]
	w.started(live, aStart(keywire.Run, 1))
	must(t, w.report(live, 1, keywire.Running, 0))
	w.started(live, aStart(keywire.Run, 2))
	ended := w.at(keydomain.RequestLive, keywire.Hour)
	_, err := w.end(ended)
	must(t, err)

	backup()
	must(t, w.svc.Reconcile(w.ctx, w.clock.Now(), true)) // an ordinary start
	for state, id := range ids {
		w.stored(id, state, "")
	}

	w.store = restore()
	w.svc = keyuse.NewService(keyuse.Deps{Store: w.store.Keys(), Clock: w.clock, Push: w.push, Server: keyServer})
	for state, id := range ids {
		w.stored(id, keydomain.RequestClosed, "restored")
		if got, err := w.check(id); err != nil || got.State != "closed" || got.Result != "restored" || got.Sealed != "" || got.Remaining != 0 {
			t.Errorf("%s: the computer's check after a restore: %s %q with %d sealed letters, %v", state, got.State, got.Result, len(got.Sealed), err)
		}
		if got, err := w.start(id, aStart(keywire.Run, 9)); err != nil || got.Authorized {
			t.Errorf("%s: a start after a restore: %+v, %v", state, got, err)
		}
		if _, err := w.end(id); err != nil {
			t.Errorf("%s: a late end: %v", state, err)
		}
		must(t, w.svc.Reconcile(w.ctx, w.clock.Now(), true))
		w.stands(id, "closed", "restored")
	}
	must(t, w.report(live, 1, keywire.Worked, 0))
	if got := w.stands(live, "closed", "restored"); got.Counts.Confirmed != 1 || got.Counts.Unknown != 1 || len(got.Runs) != 2 {
		t.Errorf("the request in use after a restore: %+v", got.Counts)
	}
	w.stored(ended, keydomain.RequestClosed, "ended")
	w.agent = computers[keydomain.RequestSent].agent
	w.ask(nil) // its computer is still allowed, and doesn't wait
}
