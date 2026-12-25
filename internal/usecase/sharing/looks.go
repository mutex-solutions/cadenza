package sharing

import (
	"sync"
	"time"
)

// silentFor is how long Share doesn't ask a source again that didn't answer.
const silentFor = time.Minute

// looks orders the questions to sources whether an admin took a copy down.
// Several can be under way for one copy, and their answers arrive in any
// order: the one asked last counts. It also knows which sources didn't answer
// lately. All of it is kept in memory only (one server process per database).
type looks struct {
	mu      sync.Mutex
	copies  map[string]*lookedAt
	silence map[string]time.Time // by host id, since when it doesn't answer
}

// lookedAt is one copy while it is asked about.
type lookedAt struct {
	keeping sync.Mutex // held while an answer is stored
	kept    int        // the latest look whose answer counted; guarded by keeping
	started int        // guarded by looks.mu, as open
	open    int
}

// look is one question about one copy.
type look struct {
	*lookedAt
	n   int
	end func()
}

func newLooks() *looks {
	return &looks{copies: map[string]*lookedAt{}, silence: map[string]time.Time{}}
}

// start begins a look at a copy; call its end when the answer is dealt with.
func (l *looks) start(copyID string) *look {
	l.mu.Lock()
	defer l.mu.Unlock()
	at := l.copies[copyID]
	if at == nil {
		at = &lookedAt{}
		l.copies[copyID] = at
	}
	at.started++
	at.open++
	return &look{lookedAt: at, n: at.started, end: func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if at.open--; at.open == 0 {
			delete(l.copies, copyID)
		}
	}}
}

// overtaken reports whether the answer to a later look counted already; if
// not, this one counts now. The caller holds keeping.
func (k *look) overtaken() bool {
	if k.n < k.kept {
		return true
	}
	k.kept = k.n
	return false
}

// heard notes whether a source answered.
func (l *looks) heard(hostID string, answered bool, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if answered {
		delete(l.silence, hostID)
	} else {
		l.silence[hostID] = now
	}
}

// silent reports whether a source didn't answer within the last minute.
func (l *looks) silent(hostID string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	since, ok := l.silence[hostID]
	return ok && now.Before(since.Add(silentFor))
}
