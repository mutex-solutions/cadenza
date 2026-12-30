package storetest

import (
	"math/rand/v2"
	"strconv"
	"sync/atomic"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

type accessRepo = access.Repo

// Many devices answer at once: one is first, and every other hears so.
func keyRaceOfAnswers(w *keyWorld) {
	id := w.allowed().ask(nil)
	var first atomic.Int32
	winner := make([]bool, raceCalls)
	for i := range raceCalls {
		w.signIn(kernel.DerivedID("d", strconv.Itoa(i)), "")
	}
	parallel(func(i int) {
		p := keyuse.Person{Owner: owner, SignIn: kernel.DerivedID("d", strconv.Itoa(i))}
		_, err := w.svc.Answer(w.ctx, p, id, keyuse.Answer{Sealed: w.sealed})
		if err == nil {
			first.Add(1)
			winner[i] = true
		} else if !kernel.HasReason(err, kernel.ReasonJustAnswered) {
			w.Errorf("answer %d: %v", i, err)
		}
	})
	if n := first.Load(); n != 1 {
		w.Fatalf("%d answers were first", n)
	}
	for i := range raceCalls {
		got, err := w.svc.Request(w.ctx, keyuse.Person{Owner: owner, SignIn: kernel.DerivedID("d", strconv.Itoa(i))}, id)
		if err != nil || got.Mine != winner[i] {
			w.Errorf("device %d: mine %t, %v; it was first: %t", i, got.Mine, err, winner[i])
		}
	}
}

// Everything that can happen to a request happens at once, from each state. It
// ends once, the sealed key is handed out at most once, and is nowhere after.
func keyRaceOfEverything(w *keyWorld) {
	for _, state := range []keydomain.RequestState{keydomain.RequestWaiting, keydomain.RequestSent, keydomain.RequestLive} {
		for range 4 {
			w.pass(keydomain.CountedFor) // what got no key before doesn't make this round wait
			w.allowed()
			seen := w.looked()
			id := w.at(state, keywire.QuarterHour)
			_, request, sig := w.aRequest(nil)
			var fetched, allowed atomic.Int32
			acts := []func() error{
				func() error { _, err := w.answer(id, 0); return err },
				func() error { _, err := w.svc.Refuse(w.ctx, owner, id); return err },
				func() error { _, err := w.svc.Stop(w.ctx, owner, id); return err },
				func() error { _, err := w.svc.Block(w.ctx, w.agent.Computer, seen); return err },
				func() error { _, err := w.svc.RemoveHelper(w.ctx, w.agent.Computer); return err },
				func() error { _, err := w.end(id); return err },
				func() error { _, err := w.svc.Ask(w.ctx, w.agent, request, sig); return err },
				func() error { return w.approve(seen.Round, false) },
				func() error { _, err := w.svc.Requests(w.ctx, w.person); return err },
				func() error { _, err := w.svc.Purge(w.ctx, w.clock.Now()); return err },
				func() error {
					got, err := w.start(id, aStart(keywire.Automatic, 1))
					if got.Authorized {
						allowed.Add(1)
					}
					return err
				},
				func() error {
					got, err := w.check(id)
					if got.Sealed != "" {
						fetched.Add(1)
					}
					return err
				},
			}
			order := rand.Perm(raceCalls) //nolint:gosec // any order will do
			parallel(func(i int) {
				if err := acts[order[i]%len(acts)](); kernel.Is(err, kernel.KindInternal) {
					w.Errorf("act %d: %v", order[i]%len(acts), err)
				}
			})
			if f, a := fetched.Load(), allowed.Load(); f > 1 || a > 1 {
				w.Errorf("from %s: the sealed key went out %d times, %d starts were allowed", state, f, a)
			}
			w.remove() // it may have been the act nobody drew
			for _, q := range w.everything() {
				if q.State != keydomain.RequestClosed || q.Result == "" || q.Sealed != "" {
					w.Errorf("from %s: %s %q with %d sealed letters", state, q.State, q.Result, len(q.Sealed))
				}
			}
			w.fresh()
			w.newSession()
		}
	}
}

// everything is all that is stored of the account's requests.
func (w *keyWorld) everything() []*keydomain.Request {
	w.Helper()
	all, err := w.store.Keys().KeyRequests(w.ctx, owner, 1000)
	must(w.T, err)
	return all
}

// Of many asks for one name at once one is taken; the others hear its id, and
// the owner is told once.
func keyRaceOfAsks(w *keyWorld) {
	w.allowed()
	type message struct{ id, request, sig string }
	all := make([]message, raceCalls)
	for i := range all {
		all[i].id, all[i].request, all[i].sig = w.aRequest(nil)
	}
	got := make([]keyuse.KeyState, raceCalls)
	parallel(func(i int) {
		var err error
		if got[i], err = w.svc.Ask(w.ctx, w.agent, all[i].request, all[i].sig); err != nil {
			w.Errorf("ask %d: %v", i, err)
		}
	})
	stored := w.everything()
	if len(stored) != 1 {
		w.Fatalf("%d requests for one name", len(stored))
	}
	for i, g := range got {
		want := keyuse.KeyState{State: "busy", ID: stored[0].ID}
		if all[i].id == stored[0].ID {
			want = keyuse.KeyState{State: "waiting"}
		}
		if g != want {
			w.Errorf("ask %d heard %+v, want %+v", i, g, want)
		}
	}
	if n := len(w.push.all()); n != 1 {
		w.Errorf("%d pushes", n)
	}
}

// Of many checks at once one gets the key.
func keyRaceOfChecks(w *keyWorld) {
	id := w.allowed().at(keydomain.RequestSent, 0)
	var fetched atomic.Int32
	parallel(func(int) {
		got, err := w.check(id)
		if err != nil || got.State != "live" {
			w.Errorf("check: %s, %v", got.State, err)
		}
		if got.Sealed != "" {
			fetched.Add(1)
		}
	})
	if n := fetched.Load(); n != 1 {
		w.Errorf("the sealed key went out %d times", n)
	}
}

// A stop and starts at once: whoever hears yes after the stop answered was
// allowed something the owner had ended. Every yes is in the history, and
// nothing else.
func keyRaceOfStopAndStart(w *keyWorld) {
	w.allowed()
	for range 5 {
		id := w.at(keydomain.RequestLive, keywire.QuarterHour)
		var stopped atomic.Bool
		var allowed atomic.Int64
		parallel(func(i int) {
			if i == raceCalls/2 {
				if _, err := w.svc.Stop(w.ctx, owner, id); err != nil {
					w.Errorf("stop: %v", err)
				}
				stopped.Store(true)
				return
			}
			late := stopped.Load()
			got, err := w.start(id, aStart(keywire.Run, int64(i+1)))
			if err != nil && !kernel.Is(err, kernel.KindConflict) { // a higher number was first
				w.Errorf("start %d: %v", i, err)
			}
			if got.Authorized {
				allowed.Add(1)
				if late {
					w.Error("a start was allowed after the stop")
				}
			}
		})
		if got, err := w.start(id, aStart(keywire.Run, 1000)); err != nil || got.Authorized || got.Result != "stopped" {
			w.Errorf("a start after the stop: %+v, %v", got, err)
		}
		if row := w.stands(id, "closed", "stopped"); row.Counts.Unknown != allowed.Load() {
			w.Errorf("%d starts allowed, %+v kept", allowed.Load(), row.Counts)
		}
	}
}

// One use is one start, however many are asked for at once.
func keyRaceOfStarts(w *keyWorld) {
	w.allowed()
	for range 5 {
		id := w.at(keydomain.RequestLive, 0)
		var allowed atomic.Int32
		parallel(func(i int) {
			got, err := w.start(id, aStart(keywire.Automatic, int64(i/2+1))) // two of each number
			if err != nil {
				w.Errorf("start %d: %v", i, err)
			}
			if got.Authorized {
				allowed.Add(1)
			}
		})
		row := w.stands(id, "closed", "consumed")
		if n := allowed.Load(); n != 1 || len(row.Runs) != 1 || row.Counts.Unknown != 1 {
			w.Errorf("%d starts allowed, %d kept", n, len(row.Runs))
		}
	}
}

// The computer is removed while a command of it runs and reports. After the
// removal answered nothing it says changes the history.
func keyRaceOfRemoval(w *keyWorld) {
	for range 5 {
		w.allowed()
		id := w.at(keydomain.RequestLive, keywire.QuarterHour)
		for n := range int64(raceCalls) {
			w.started(id, aStart(keywire.Run, n+1))
		}
		var removed atomic.Bool
		var taken atomic.Int64
		parallel(func(i int) {
			if i == raceCalls/2 {
				if _, err := w.svc.RemoveHelper(w.ctx, w.agent.Computer); err != nil {
					w.Errorf("remove: %v", err)
				}
				removed.Store(true)
				return
			}
			late := removed.Load()
			err := w.report(id, int64(i+1), keywire.Worked, 0)
			switch {
			case err == nil && late:
				w.Error("a report was taken after the removal")
			case err == nil:
				taken.Add(1)
			case !kernel.HasReason(err, kernel.ReasonNotPaired):
				w.Errorf("report %d: %v", i, err)
			}
		})
		if row := w.stands(id, "closed", "stopped"); !row.Removed || row.Counts.Confirmed != taken.Load() || row.Counts.Confirmed+row.Counts.Unknown != raceCalls {
			w.Errorf("%d reports taken, %+v kept", taken.Load(), row.Counts)
		}
		w.fresh()
		w.newSession()
	}
}
