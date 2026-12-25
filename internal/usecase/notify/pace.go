// One account's share of what the server sends: a push provider or the push
// relay limits a whole server, so an account that floods must not use up
// what the others need.

package notify

import (
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// SendsPerMinute is how many notifications one account's devices get in a
// minute, all of them together. More than any person reads; an agent in a
// loop reaches it.
const SendsPerMinute = 120

// pace counts each account's sends in fixed minutes. It keeps live minutes
// only.
type pace struct {
	mu   sync.Mutex
	seen map[kernel.OwnerID]paceCount
}

type paceCount struct {
	start time.Time
	n     int
}

// allow counts one send of owner at now. Past SendsPerMinute it answers
// false, and first is true for the first one refused in that minute.
func (p *pace) allow(owner kernel.OwnerID, now time.Time) (ok, first bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for k, c := range p.seen {
		if now.Sub(c.start) >= time.Minute {
			delete(p.seen, k)
		}
	}
	c, live := p.seen[owner]
	if !live {
		c.start = now
	}
	c.n++
	if p.seen == nil {
		p.seen = map[kernel.OwnerID]paceCount{}
	}
	p.seen[owner] = c
	return c.n <= SendsPerMinute, c.n == SendsPerMinute+1
}
