//go:build linux || darwin

package cli

import (
	"context"
	"os"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/launch"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// A server that takes no call for a while, or is away, still has to hear how a command and
// its key ended, or the person reads that nobody knows. Nothing waits for that:
// what couldn't be said is kept, and said once there is room.

type lateWords struct {
	sync.Mutex
	all  []w.Statement
	from time.Duration // when the server takes the next one
	next time.Duration // how long to wait after one that got no answer
}

// again reports whether to try once more, and notes when. A server that is away
// says nothing of that, so the pauses grow.
func (l *lateWords) again(said keyAnswer, now time.Duration) bool {
	switch {
	case said.wait > 0:
		l.from = now + said.wait
	case said.away, said.reason == kernel.ReasonStale: // a clock can be put right
		l.next = min(max(2*l.next, time.Second), longestQuiet)
		l.from = now + l.next
	default:
		l.next = 0
		return false
	}
	return true
}

// longestLate is how long a helper that has nothing else to do tries, and
// brieflyLate a command, which its agent waits for: the next one tries again.
const (
	longestLate = 10 * time.Minute
	brieflyLate = 5 * time.Second
)

// sayPlainly says s. An older server refuses how a run ended when it doesn't know
// the reason: it hears that again in words that it has, or the run would seem to
// go on.
func (k *keyAgent) sayPlainly(ctx context.Context, s w.Statement) keyAnswer {
	said := k.say(ctx, s)
	for s.Op == w.OpReport && s.Method == "" && s.Reason != "" && said.final() && said.reason == "" {
		if s.Reason == w.Unheard {
			s.Reason = w.Lost
		} else {
			s.Reason = ""
		}
		said = k.say(ctx, s)
	}
	return said
}

// tell says s to the server, now or once it takes calls again.
func (k *keyAgent) tell(ctx context.Context, s w.Statement) {
	k.late.Lock()
	defer k.late.Unlock()
	// Each in its turn.
	if len(k.late.all) > 0 || k.late.again(k.sayPlainly(ctx, s), k.clock.Awake()) {
		k.late.all = append(k.late.all, s)
	}
}

func (k *keyAgent) end(ctx context.Context, id, reason string) {
	k.tell(context.WithoutCancel(ctx), w.Statement{Op: w.OpEnd, ID: id, Reason: reason})
}

// sayOver says why the key is over, if the server doesn't know yet. It does so
// at once and beside the rest: a command may take seconds to end, and the
// values don't wait for the server.
func (h *keeper) sayOver(ctx context.Context) {
	if h.over != "" {
		h.reports.Go(func() { h.end(ctx, h.plan.ID, h.over) })
	}
}

// sendLate says what was kept, if it is time.
func (k *keyAgent) sendLate(ctx context.Context) {
	k.late.Lock()
	defer k.late.Unlock()
	for len(k.late.all) > 0 && k.clock.Awake() >= k.late.from {
		if k.late.again(k.sayPlainly(ctx, k.late.all[0]), k.clock.Awake()) {
			return
		}
		k.late.all = k.late.all[1:]
	}
}

// afterwards is closed once all is done: tidy, and what is still to be said,
// also of what tidy found.
func (h *keeper) afterwards(ctx context.Context, tidy <-chan struct{}) <-chan struct{} {
	h.reports.Wait()
	if tidy == nil && h.allSaid() {
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.sayAll(ctx, longestLate)
		if tidy != nil {
			<-tidy
			h.sayAll(ctx, longestLate)
		}
	}()
	return done
}

func (k *keyAgent) allSaid() bool {
	k.late.Lock()
	defer k.late.Unlock()
	return len(k.late.all) == 0
}

// sayAll says what was kept, and goes on trying for that long.
func (k *keyAgent) sayAll(ctx context.Context, most time.Duration) {
	for until := k.clock.Awake() + most; k.clock.Awake() < until; {
		if k.sendLate(ctx); k.allSaid() || k.a.Sleep(ctx, time.Second) != nil {
			return
		}
	}
}

// endOthers ends the session's keys of other names that nobody keeps any more:
// their helper is gone, so its lock is free. The keys were listed before the
// locks are looked at, and a helper has its lock before it asks for a key: one
// that lives is never taken for gone. The command goes on meanwhile, and waits
// at its own end for as long as brieflyLate, however many there are.
func (k *keyAgent) endOthers(ctx context.Context, open []w.Grant) {
	var ids, marks []string
	var locks []*os.File
	for _, g := range open {
		one := keyAgent{path: k.pathOf(g.Name)}
		if lock := lookAtLock(one.path); lock != nil {
			ids, marks, locks = append(ids, g.ID), append(marks, one.mark()), append(locks, lock)
		}
	}
	if len(ids) == 0 {
		return
	}
	launch.EndMarked(marks...)
	for _, lock := range locks {
		_ = lock.Close()
	}
	// What it couldn't say is its own: the key of this command waits for none of it.
	other := &keyAgent{a: k.a, server: k.server, identity: k.identity, clock: k.clock}
	k.others.Go(func() {
		ctx, cancel := context.WithTimeout(ctx, brieflyLate)
		defer cancel()
		for _, id := range ids {
			other.tell(ctx, w.Statement{Op: w.OpEnd, ID: id, Reason: w.EndLost})
		}
		other.sayAll(ctx, brieflyLate)
	})
}
