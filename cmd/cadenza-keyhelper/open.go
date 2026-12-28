package main

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const (
	stateClosed = "closed" // the server's word for a request that is over

	// forgotten is when the server has closed a request by itself: a minute
	// after the ten a request has. A little more, for calls on their way.
	forgotten = 11*time.Minute + 10*time.Second
	lookEvery = 20 * time.Millisecond
)

// openRequests are the requests the server may still hold open. The manager
// ends a request at once and tells the server later; a helper that ends has to
// know whether that is done.
type openRequests struct {
	clock keyhelper.Clock

	mu  sync.Mutex
	all map[string]*openRequest // by id
}

type openRequest struct {
	until time.Duration // when nobody asks for it any more, by Clock.Awake
	known bool          // the program waits, so the server has the request
}

// add begins with the signature: before it, no server can know the request.
func (o *openRequests) add(id string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.all[id] = &openRequest{until: o.clock.Awake() + forgotten}
	o.sweep()
}

func (o *openRequests) known(id string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if r := o.all[id]; r != nil {
		r.known = true
	}
}

// heard keeps what the server's answer says about the request.
func (o *openRequests) heard(id string, closed bool, err error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	r := o.all[id]
	// A server that doesn't know a request nobody waited for may still get it.
	if r != nil && (err == nil && closed || errors.Is(err, keyhelper.ErrGone) && r.known) {
		delete(o.all, id)
	}
}

// sweep drops what the server closed by itself. o.mu is held.
func (o *openRequests) sweep() {
	for id, r := range o.all {
		if o.clock.Awake() >= r.until {
			delete(o.all, id)
		}
	}
}

func (o *openRequests) none() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.sweep()
	return len(o.all) == 0
}

// wait returns when the server knows that every request is over, or after
// limit. An end is told only after its key is wiped.
func (o *openRequests) wait(limit time.Duration) {
	late := time.After(limit)
	look := time.NewTicker(lookEvery)
	defer look.Stop()
	for !o.none() {
		select {
		case <-late:
			return
		case <-look.C:
		}
	}
}

// signer notes each request it signs.
type signer struct {
	keyhelper.Identity
	open *openRequests
}

func (s signer) Sign(prefix string, body []byte) []byte {
	if r, err := keywire.ParseRequest(body); err == nil { // nothing else it signs reads as one
		s.open.add(r.ID)
	}
	return s.Identity.Sign(prefix, body)
}

// teller notes what the server answers.
type teller struct {
	keyhelper.Relay
	open *openRequests
}

func (t teller) Check(ctx context.Context, id string, uses, status int) (keyhelper.CheckReply, error) {
	reply, err := t.Relay.Check(ctx, id, uses, status)
	t.open.heard(id, reply.State == stateClosed, err)
	return reply, err
}

func (t teller) End(ctx context.Context, id, reason string, uses, status int) error {
	err := t.Relay.End(ctx, id, reason, uses, status)
	t.open.heard(id, true, err)
	return err
}
