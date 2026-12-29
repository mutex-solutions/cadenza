package fileshare

import (
	"context"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const (
	// Packing a file reads, compresses and stores up to its whole limit.
	maxPackingAccount = 2
	maxPackingServer  = 4
	// packingWait is how long an export waits for others to finish.
	packingWait = 15 * time.Second
)

// packing counts the files being packed. freed is closed and replaced when one
// ends, which wakes every export that waits.
type packing struct {
	mu    sync.Mutex
	by    map[kernel.OwnerID]int
	all   int
	freed chan struct{}
}

func newPacking() *packing {
	return &packing{by: map[kernel.OwnerID]int{}, freed: make(chan struct{})}
}

// take waits for a place, at most until busy ends. Call release when the file
// is stored.
func (p *packing) take(ctx context.Context, owner kernel.OwnerID, busy <-chan time.Time) (release func(), err error) {
	for {
		freed, ok := p.try(owner)
		if ok {
			return func() { p.release(owner) }, nil
		}
		select {
		case <-freed:
		case <-busy:
			return nil, kernel.Unavailable("the server is busy with other exports").WithFix("try again in a minute")
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (p *packing) try(owner kernel.OwnerID) (freed <-chan struct{}, ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.all >= maxPackingServer || p.by[owner] >= maxPackingAccount {
		return p.freed, false
	}
	p.all++
	p.by[owner]++
	return nil, true
}

func (p *packing) release(owner kernel.OwnerID) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.all--
	if p.by[owner]--; p.by[owner] == 0 {
		delete(p.by, owner)
	}
	close(p.freed)
	p.freed = make(chan struct{})
}
