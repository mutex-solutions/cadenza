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
	id := w.allowed().ask()
	var first atomic.Int32
	winner := make([]bool, raceCalls)
	parallel(func(i int) {
		p := keyuse.Person{Owner: owner, SignIn: kernel.DerivedID("d", strconv.Itoa(i))}
		_, err := w.svc.Answer(w.ctx, p, id, keyuse.Answer{Sealed: w.sealed, SeenWarn: "no"})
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
	w.allowed()
	for _, state := range []keydomain.RequestState{keydomain.RequestWaiting, keydomain.RequestSent, keydomain.RequestLive, keydomain.RequestStopping} {
		for range 4 {
			round := w.helperRow().Round
			id := w.at(state)
			next, request, sig := w.aRequest(nil)
			var fetched atomic.Int32
			acts := []func() error{
				func() error { _, err := w.answer(id); return err },
				func() error { _, err := w.svc.Refuse(w.ctx, owner, id); return err },
				func() error { _, err := w.svc.Stop(w.ctx, owner, id); return err },
				func() error { _, err := w.block(); return err },
				func() error { _, err := w.svc.RemoveHelper(w.ctx, owner, w.agent.MachineID); return err },
				func() error { _, err := w.end(id, 1, 200, keywire.EndExit); return err },
				func() error { _, err := w.svc.Ask(w.ctx, w.agent, request, sig); return err },
				func() error { return w.approve(round, false) },
				func() error { _, err := w.svc.Requests(w.ctx, w.person); return err },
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
				if err := acts[order[i]%len(acts)](); kernel.Is(err, kernel.KindInternal) {
					w.Errorf("act %d: %v", order[i]%len(acts), err)
				}
			})
			if n := fetched.Load(); n > 1 {
				w.Errorf("from %s: the sealed key went out %d times", state, n)
			}
			q, err := w.store.Keys().KeyRequest(w.ctx, owner, id)
			must(w.T, err)
			if q.State != keydomain.RequestClosed || q.Result == "" || q.Sealed != "" {
				w.Errorf("from %s: %s %q with %d sealed letters", state, q.State, q.Result, len(q.Sealed))
			}
			if got := w.helperRow(); got.State != "removed" {
				w.Errorf("from %s: the computer is %s", state, got.State)
			}
			w.freshStart(next)
		}
	}
}

// freshStart allows the computer again, with nothing open and no wait.
func (w *keyWorld) freshStart(next string) {
	w.Helper()
	if q, err := w.store.Keys().KeyRequest(w.ctx, owner, next); err == nil && q.State != keydomain.RequestClosed {
		w.Errorf("a request of a removed computer is %s", q.State)
	}
	_, err := w.pair(w.helper)
	must(w.T, err)
	must(w.T, w.approve(w.helperRow().Round, false))
	w.pass(31 * 60 * 1e9)
}

// The end of a request can arrive before the request does. Sent again, it
// leaves nothing waiting.
func keyRaceOfAskAndEnd(w *keyWorld) {
	w.allowed()
	for range 5 {
		id, request, sig := w.aRequest(nil)
		parallel(func(i int) {
			if i%2 == 0 {
				if _, err := w.svc.Ask(w.ctx, w.agent, request, sig); err != nil {
					w.Errorf("ask: %v", err)
				}
			} else if _, err := w.end(id, 0, 0, keywire.EndExit); err != nil && !kernel.Is(err, kernel.KindNotFound) {
				w.Errorf("end: %v", err)
			}
		})
		if got, err := w.end(id, 0, 0, keywire.EndExit); err != nil || got.State != "closed" {
			w.Errorf("the end sent again: %+v, %v", got, err)
		}
		_, err := w.tryAsk()
		w.refused("the next ask", err, kernel.KindRateLimited, kernel.ReasonTooMany)
		w.pass(31 * 60 * 1e9)
	}
	if n := len(w.push.all()); n != 5 {
		w.Errorf("%d pushes for 5 requests", n)
	}
}

// Of many checks at once one gets the key.
func keyRaceOfChecks(w *keyWorld) {
	id := w.allowed().at(keydomain.RequestSent)
	var fetched atomic.Int32
	parallel(func(int) {
		got, err := w.check(id, 0, 0)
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
