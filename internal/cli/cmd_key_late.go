//go:build linux || darwin

package cli

import (
	"context"
	"sync"
	"time"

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
	case said.away:
		l.next = min(max(2*l.next, time.Second), longestQuiet)
		l.from = now + l.next
	default:
		l.next = 0
		return false
	}
	return true
}

// longestLate is how long a helper that has nothing else to do tries.
const longestLate = 10 * time.Minute

// tell reports whether the server took it, or is going to hear it later.
func (h *keeper) tell(ctx context.Context, s w.Statement) bool {
	h.late.Lock()
	defer h.late.Unlock()
	if len(h.late.all) > 0 { // each in its turn
		h.late.all = append(h.late.all, s)
		return true
	}
	said := h.say(ctx, s)
	if h.late.again(said, h.clock.Awake()) {
		h.late.all = append(h.late.all, s)
		return true
	}
	return said.ok
}

func (h *keeper) end(ctx context.Context, id, reason string) {
	h.tell(context.WithoutCancel(ctx), w.Statement{Op: w.OpEnd, ID: id, Reason: reason})
}

// sendLate says what was kept, if it is time.
func (h *keeper) sendLate(ctx context.Context) {
	h.late.Lock()
	defer h.late.Unlock()
	for len(h.late.all) > 0 && h.clock.Awake() >= h.late.from {
		if h.late.again(h.say(ctx, h.late.all[0]), h.clock.Awake()) {
			return
		}
		h.late.all = h.late.all[1:]
	}
}

// afterwards is closed once all is done: tidy, and what is still to be said,
// also of what tidy found.
func (h *keeper) afterwards(ctx context.Context, tidy <-chan struct{}) <-chan struct{} {
	if tidy == nil && h.allSaid() {
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.sayAll(ctx)
		if tidy != nil {
			<-tidy
			h.sayAll(ctx)
		}
	}()
	return done
}

func (h *keeper) allSaid() bool {
	h.late.Lock()
	defer h.late.Unlock()
	return len(h.late.all) == 0
}

func (h *keeper) sayAll(ctx context.Context) {
	for until := h.clock.Awake() + longestLate; h.clock.Awake() < until; {
		if h.sendLate(ctx); h.allSaid() || h.a.Sleep(ctx, time.Second) != nil {
			return
		}
	}
}
