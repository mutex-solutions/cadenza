package fileshare

import (
	"context"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const (
	// Packing or opening a file reads, unpacks or compresses, and stores up to
	// its whole limit.
	maxPackingAccount = 2
	maxPackingServer  = 4
	// packingWait is how long an export or an opening waits for others to finish.
	packingWait = 15 * time.Second
)

// packing counts the files being packed, or those being opened. freed is closed
// and replaced when one ends, which wakes everybody who waits.
type packing struct {
	busy  string // what the server says when no place gets free
	mu    sync.Mutex
	by    map[kernel.OwnerID]int
	all   int
	freed chan struct{}
}

func newPacking(busy string) *packing {
	return &packing{busy: busy, by: map[kernel.OwnerID]int{}, freed: make(chan struct{})}
}

// takeInTime waits packingWait at most for a place.
func (p *packing) takeInTime(ctx context.Context, owner kernel.OwnerID) (release func(), err error) {
	t := time.NewTimer(packingWait)
	defer t.Stop()
	return p.take(ctx, owner, t.C)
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
			return nil, kernel.Unavailable("the server is busy %s", p.busy).WithFix("try again in a minute")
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
