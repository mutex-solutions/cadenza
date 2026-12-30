package keydomain

import (
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// waits is how long a session or computer waits after its first, second and every later
// request in a row that got no key.
var waits = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute}

// maxWaiting is how many requests, each for a name of its own, may be open from one session, and maxWaitingHere from all sessions of a computer:
// an agent names its sessions itself.
const (
	maxWaiting     = 5
	maxWaitingHere = 10
)

const (
	// freeHere is how many requests of a computer in a row may get no key before
	// all of its sessions wait: other agents work there too.
	freeHere = 2
	// CountedFor is how long a request without a key counts for its computer.
	CountedFor = 24 * time.Hour
)

// Full is an error while as many requests of the session, or of its computer,
// are open as may be. open are the computer's, and the wait is until the first of
// them runs out.
func Full(open []*Request, sessionID string, now time.Time) error {
	var here, own []*Request
	for _, q := range open {
		if !q.Open() {
			continue
		}
		here = append(here, q)
		if q.SessionID == sessionID {
			own = append(own, q)
		}
	}
	if len(own) >= maxWaiting {
		return full("session", own, now)
	}
	if len(here) >= maxWaitingHere {
		return full("computer", here, now)
	}
	return nil
}

func full(whose string, waiting []*Request, now time.Time) error {
	until := func(q *Request) time.Time {
		if q.State == RequestWaiting {
			return q.Deadline
		}
		at, _ := q.ends()
		return at
	}
	first := slices.MinFunc(waiting, func(a, b *Request) int { return until(a).Compare(until(b)) })
	e := kernel.RateLimited(until(first).Sub(now)).WithReason(kernel.ReasonTooMany)
	e.Msg = "this " + whose + " has as many requests for keys open as it may"
	return e
}

// Past is what a request leaves for the next one of its session or computer.
type Past struct {
	ID, Name, Method, Site       string
	State                        RequestState
	Result                       string
	GivenAt, ExpiresAt, ClosedAt time.Time
}

// Waits is an error while a session has to wait before it asks again. A
// request the agent took back itself counts one step less than a refusal or
// one nobody answered, so the first may be asked again at once.
func Waits(past []Past, now time.Time) error { return waitAfter("session", without(past), 0, now) }

// WaitsHere is Waits for a whole computer, whose sessions asked for past: a new
// session doesn't begin anew. Only what ended after the last key was given, and
// within CountedFor, counts, and the first of them are free.
func WaitsHere(past []Past, now time.Time) error {
	from := now.Add(-CountedFor)
	for _, p := range past {
		got := p.GivenAt
		if p.Result == keywire.Done {
			got = p.ClosedAt
		}
		if got.After(from) {
			from = got
		}
	}
	past = slices.DeleteFunc(without(past), func(p Past) bool { return !p.GivenAt.IsZero() || !p.ClosedAt.After(from) })
	return waitAfter("computer", past, freeHere, now)
}

// without are those that ended by what the agent or the owner did, the last to
// end first.
func without(past []Past) []Past {
	past = slices.DeleteFunc(slices.Clone(past), func(p Past) bool {
		return p.State != RequestClosed || p.Result == keywire.Restored || p.Result == keywire.Off || p.Result == keywire.Upgraded
	})
	slices.SortStableFunc(past, func(a, b Past) int { return b.ClosedAt.Compare(a.ClosedAt) })
	return past
}

func waitAfter(whose string, past []Past, free int, now time.Time) error {
	steps := slices.IndexFunc(past, func(p Past) bool { return !p.GivenAt.IsZero() || p.Result == keywire.Done })
	if steps < 0 {
		steps = len(past)
	}
	if steps > 0 && past[0].Result == keywire.Ended {
		steps--
	}
	if steps -= free; steps <= 0 {
		return nil
	}
	left := past[0].ClosedAt.Add(waits[min(steps, len(waits))-1]).Sub(now)
	if left <= 0 {
		return nil
	}
	e := kernel.RateLimited(left).WithReason(kernel.ReasonTooMany)
	e.Msg = "the last request for a key from this " + whose + " got none"
	return e
}
