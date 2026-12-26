package httpapi

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// openCallsPerAccount is far more than all of one person's browsers, phones
// and agents hold open at once.
const openCallsPerAccount = kernel.OpenStreams

// openCalls counts the calls each account holds open: live streams and waits
// for a decision, over HTTP and MCP. Each costs the server memory and a
// sign-in check now and then, so an account may hold only so many.
type openCalls struct {
	mu      sync.Mutex
	by      map[kernel.OwnerID]int
	refused atomic.Int64 // since the server started
}

// OpenCallsRefused is how many streams and waits were refused since the
// server started because their account held too many (for metrics).
func (a *API) OpenCallsRefused() int64 { return a.open.refused.Load() }

// HoldOpen counts one call owner holds open, on this API or the MCP
// endpoint, until leave runs, or refuses it when the account has too many.
func (a *API) HoldOpen(owner kernel.OwnerID) (leave func(), err error) {
	limit := openCallsPerAccount
	if a.d.Accounts != nil {
		limit = a.d.Accounts.Limits(owner).Streams
	}
	return a.open.enter(owner, limit)
}

// enter counts one call of owner until the returned function runs, or
// refuses it.
func (o *openCalls) enter(owner kernel.OwnerID, limit int) (leave func(), err error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.by[owner] >= limit {
		o.refused.Add(1)
		e := kernel.RateLimited(10 * time.Second)
		e.Msg = "too many waits and live pages are open on this account"
		return nil, e
	}
	if o.by == nil {
		o.by = map[kernel.OwnerID]int{}
	}
	o.by[owner]++
	return func() {
		o.mu.Lock()
		defer o.mu.Unlock()
		if o.by[owner]--; o.by[owner] <= 0 {
			delete(o.by, owner)
		}
	}, nil
}
