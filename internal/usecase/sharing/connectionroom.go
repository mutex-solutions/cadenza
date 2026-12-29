package sharing

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// How many connections by code are kept at once: requests other servers made
// here, and connections started here, in all and by one account. An IPv4
// address or an IPv6 /48 makes at most ten requests a minute, so it holds a
// small part of them; a /48 never more than a tenth.
const (
	maxConnRequests          = 5000
	maxConnRequestsOfNetwork = 500
	maxConnStarts            = 1000
	maxConnStartsOfOne       = 20
)

func errTooManyConnecting() error {
	return &kernel.Error{Kind: kernel.KindRateLimited, Msg: "too many connections are waiting to be confirmed",
		Fix: "try again in a few minutes", RetryAfter: time.Minute}
}

// over reports whether nobody waits for the request any more.
func (r *connRequest) over(now time.Time) bool {
	switch r.status {
	case ConnPending:
		return now.After(r.created.Add(ConnectionTTL))
	case ConnConnected:
		return r.claimed // until then its server still comes for the key
	}
	return r.status != connApproving
}

// over reports whether nobody waits for the connection any more.
func (st *connStart) over(now time.Time) bool {
	return !st.asking && (st.status != ConnPending || now.After(st.expires))
}

// add keeps r. Called with mu held.
func (c *connections) add(r *connRequest) {
	c.byCode[r.code] = r
	c.requests[r.id] = r
	c.byAge = append(c.byAge, r)
	c.waiting[r.network]++
}

// remove forgets r. Called with mu held.
func (c *connections) remove(r *connRequest) {
	if c.requests[r.id] != r {
		return
	}
	delete(c.byCode, r.code)
	delete(c.requests, r.id)
	if !r.settled {
		c.settle(r)
	}
}

// settle stops counting r once nobody waits for it: r is over. Called with mu
// held.
func (c *connections) settle(r *connRequest) {
	r.settled = true
	c.over = append(c.over, r)
	if c.waiting[r.network]--; c.waiting[r.network] == 0 {
		delete(c.waiting, r.network)
	}
}

// changed settles r if its new status ended it. Called with mu held.
func (c *connections) changed(r *connRequest, now time.Time) {
	if !r.settled && r.over(now) {
		c.settle(r)
	}
}

// roomForRequest reports whether one more request from network ("" for an IPv4
// address) fits. A full list drops one that is over, never one that still
// waits. It looks at each request once, when its time ends, and not at all of
// them for every new one. Called with mu held.
func (c *connections) roomForRequest(network string, now time.Time) bool {
	for len(c.byAge) > 0 && now.After(c.byAge[0].created.Add(ConnectionTTL)) {
		c.changed(c.byAge[0], now)
		c.byAge = c.byAge[1:]
	}
	if network != "" && c.waiting[network] >= maxConnRequestsOfNetwork {
		return false
	}
	for len(c.requests) >= maxConnRequests && len(c.over) > 0 {
		c.remove(c.over[0])
		c.over = c.over[1:]
	}
	return len(c.requests) < maxConnRequests
}

func (c *connections) mayStart(owner string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.roomForStart(owner, now)
}

// roomForStart is roomForRequest for a connection that owner starts: their own
// list and the whole server's need room. Called with mu held.
func (c *connections) roomForStart(owner string, now time.Time) bool {
	own := 0
	var oldest, oldestOwn *connStart
	for _, st := range c.starts {
		over := st.over(now)
		if over && (oldest == nil || st.expires.Before(oldest.expires)) {
			oldest = st
		}
		if st.owner != owner {
			continue
		}
		own++
		if over && (oldestOwn == nil || st.expires.Before(oldestOwn.expires)) {
			oldestOwn = st
		}
	}
	switch {
	case own >= maxConnStartsOfOne:
		oldest = oldestOwn
	case len(c.starts) < maxConnStarts:
		return true
	}
	if oldest == nil {
		return false
	}
	delete(c.starts, oldest.id)
	return true
}
