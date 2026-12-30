package storetest

import (
	"fmt"
	"sync"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// An answer and the end of its sign-in at once: the answer is refused, and
// nothing of it stored, or it is closed. It is never left open.
func keyRaceOfSignOut(w *keyWorld) {
	w.withAccount()
	for _, way := range signOuts() {
		open := 0
		for range 50 {
			w.signInAgain()
			r, id := w.round()
			p := w.signIns()
			start := make(chan struct{})
			var answered, ended, listed error
			var all sync.WaitGroup
			all.Go(func() {
				<-start
				_, answered = r.svc.Answer(w.ctx, keyuse.Person{Owner: owner, SignIn: way.who(p)}, id, keyuse.Answer{Sealed: w.sealed, Duration: keywire.QuarterHour})
			})
			all.Go(func() { <-start; ended = way.end(w, p) })
			// The list locks every computer with an open request, one after the other.
			all.Go(func() { <-start; _, listed = w.svc.Requests(w.ctx, keyuse.Person{Owner: owner, SignIn: p.other}) })
			close(start)
			all.Wait()
			must(w.T, ended)
			must(w.T, listed)
			q, err := w.store.Keys().KeyRequest(w.ctx, owner, id)
			must(w.T, err)
			if q.State == keydomain.RequestSent || q.State == keydomain.RequestLive || q.Sealed != "" {
				open++
			}
			if answered != nil && !kernel.Is(answered, kernel.KindUnauthorized) && !kernel.HasReason(answered, kernel.ReasonClosed) {
				w.Errorf("%s: the answer: %v", way.name, answered)
			}
			if kernel.Is(answered, kernel.KindUnauthorized) && q.AnsweredBy != "" {
				w.Errorf("%s: something of a refused answer is stored", way.name)
			}
		}
		if open > 0 {
			w.Errorf("%s: %d of 50 answers stay open", way.name, open)
		}
	}
}

// Who was signed out meanwhile gives nothing and allows no computer, and
// hears what every other call would say.
func keySignedOutGivesNothing(w *keyWorld) {
	w.withAccount()
	for _, way := range signOuts() {
		w.signInAgain()
		r, id := w.round()
		p := w.signIns()
		must(w.T, way.end(w, p))
		r.person.SignIn = way.who(p)
		_, err := r.answer(id, keywire.QuarterHour)
		if way.name != "Local reset" { // it removed the computer too
			r.refused(way.name+": answering", err, kernel.KindUnauthorized, "")
		}
		before, err := w.store.Keys().KeyHelper(w.ctx, owner, r.agent.MachineID)
		must(w.T, err)
		r.refused(way.name+": allowing a computer", r.approve(before.Round, false), kernel.KindUnauthorized, "")
		after, err := w.store.Keys().KeyHelper(w.ctx, owner, r.agent.MachineID)
		must(w.T, err)
		if fmt.Sprint(before) != fmt.Sprint(after) {
			w.Errorf("%s: the computer changed: %+v, before %+v", way.name, after, before)
		}
		if q, err := w.store.Keys().KeyRequest(w.ctx, owner, id); err != nil || q.AnsweredBy != "" || q.Sealed != "" {
			w.Errorf("%s: something of the answer is stored: %+v, %v", way.name, q, err)
		}
	}
}
