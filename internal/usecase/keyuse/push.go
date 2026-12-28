package keyuse

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Limits of telling phones. A push that finds no room is left out: the owner
// still finds the request in the history.
const (
	maxTelling      = 64 // requests at one time, waiting ones included
	maxTellingOwner = 4  // of one account, so that it never takes all the room
	tellFor         = 30 * time.Second
)

// Phones tells an owner's phones of a request (notify.Service).
type Phones interface {
	KeyRequested(ctx context.Context, owner kernel.OwnerID, id string, signIns []string) (sent int, err error)
}

// PhonePush is the Push that tells phones, off the agent's call: Run sends.
type PhonePush struct {
	phones Phones
	log    *slog.Logger
	queue  chan newRequest

	mu      sync.Mutex
	telling map[kernel.OwnerID]int
	total   int
}

type newRequest struct {
	owner   kernel.OwnerID
	id      string
	signIns []string
}

// NewPhonePush returns the push. Nothing is sent before Run.
func NewPhonePush(phones Phones, log *slog.Logger) *PhonePush {
	return &PhonePush{phones: phones, log: log, queue: make(chan newRequest, maxTelling), telling: map[kernel.OwnerID]int{}}
}

// KeyRequested takes the request for Run to send, and returns at once.
func (p *PhonePush) KeyRequested(ctx context.Context, owner kernel.OwnerID, id string, signIns []string) {
	if !p.enter(owner) {
		p.log.WarnContext(ctx, "too many requests for a key at once; phones were not told of one", "request", id)
		return
	}
	p.queue <- newRequest{owner, id, signIns} // never blocks: enter lets no more in than it holds
}

// Run sends until ctx ends, and returns once no send is under way. What still
// waits then is left out.
func (p *PhonePush) Run(ctx context.Context) {
	var sends sync.WaitGroup
	defer sends.Wait()
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case r := <-p.queue:
			sends.Go(func() { p.tell(ctx, r) })
		}
	}
}

func (p *PhonePush) tell(ctx context.Context, r newRequest) {
	defer p.leave(r.owner)
	// Nobody waits for this answer: a fault here must not end the server. What
	// it says may repeat what was sent, so it stays out of the log.
	defer func() {
		if recover() != nil {
			p.log.ErrorContext(ctx, "telling phones of a request for a key panicked", "request", r.id)
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, tellFor)
	defer cancel()
	if _, err := p.phones.KeyRequested(ctx, r.owner, r.id, r.signIns); err != nil {
		p.log.WarnContext(ctx, "phones could not be told of a request for a key", "request", r.id, "error", err)
	}
}

func (p *PhonePush) enter(owner kernel.OwnerID) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.total >= maxTelling || p.telling[owner] >= maxTellingOwner {
		return false
	}
	p.total++
	p.telling[owner]++
	return true
}

func (p *PhonePush) leave(owner kernel.OwnerID) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.total--
	if p.telling[owner]--; p.telling[owner] == 0 {
		delete(p.telling, owner)
	}
}
