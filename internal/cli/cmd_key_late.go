//go:build linux || darwin

package cli

import (
	"context"
	"sync"
	"time"

	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// A server that takes no call for a while still has to hear how a command and
// its key ended, or the person reads that nobody knows. Nothing waits for that:
// what couldn't be said is kept, and said once there is room.

type lateWords struct {
	sync.Mutex
	all  []w.Statement
	from time.Duration // when the server takes the next one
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
	if said.wait > 0 {
		h.late.all, h.late.from = append(h.late.all, s), h.clock.Awake()+said.wait
	}
	return said.ok || said.wait > 0
}

func (h *keeper) end(ctx context.Context, id, reason string) {
	h.tell(context.WithoutCancel(ctx), w.Statement{Op: w.OpEnd, ID: id, Reason: reason})
}

// sendLate says what was kept, if it is time.
func (h *keeper) sendLate(ctx context.Context) {
	h.late.Lock()
	defer h.late.Unlock()
	for len(h.late.all) > 0 && h.clock.Awake() >= h.late.from {
		if said := h.say(ctx, h.late.all[0]); said.wait > 0 {
			h.late.from = h.clock.Awake() + said.wait
			return
		}
		h.late.all = h.late.all[1:]
	}
}

// afterwards is closed once both are done: tidy, and what is still to be said.
func (h *keeper) afterwards(ctx context.Context, tidy <-chan struct{}) <-chan struct{} {
	h.late.Lock()
	nothing := len(h.late.all) == 0
	h.late.Unlock()
	if nothing {
		return tidy
	}
	ctx = context.WithoutCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for until := h.clock.Awake() + longestLate; h.clock.Awake() < until; {
			h.sendLate(ctx)
			h.late.Lock()
			nothing := len(h.late.all) == 0
			h.late.Unlock()
			if nothing || h.a.Sleep(ctx, time.Second) != nil {
				break
			}
		}
		if tidy != nil {
			<-tidy
		}
	}()
	return done
}
