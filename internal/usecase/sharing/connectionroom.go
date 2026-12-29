package sharing

import (
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// How many connections by code are kept at once: requests other servers made
// here, and connections started here, in all and by one account. An address
// makes at most ten requests a minute, so it holds a small part of them. An
// IPv6 /48 has many addresses of that kind and holds a tenth at most.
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

// roomForRequest reports whether one more request from network ("" for an IPv4
// address) fits. A full list drops the oldest one that is over, never one that
// still waits. Called with mu held.
func (c *connections) roomForRequest(network string, now time.Time) bool {
	if network != "" {
		waiting := 0
		for _, r := range c.requests {
			if r.network == network && !r.over(now) {
				waiting++
			}
		}
		if waiting >= maxConnRequestsOfNetwork {
			return false
		}
	}
	if len(c.requests) < maxConnRequests {
		return true
	}
	var oldest *connRequest
	for _, r := range c.requests {
		if r.over(now) && (oldest == nil || r.created.Before(oldest.created)) {
			oldest = r
		}
	}
	if oldest == nil {
		return false
	}
	delete(c.byCode, oldest.code)
	delete(c.requests, oldest.id)
	return true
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
