package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/control"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/gate"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/grant"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/leaf"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/memory"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/pairing"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/permit"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/swap"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const (
	// lastWords is how long an ending helper goes on telling the server what
	// is over. The service managers kill it after 10 seconds.
	lastWords = 8 * time.Second

	reachTime = 5 * time.Second // to reach the server
	maxHeader = 16 << 10        // of its answer
)

// system is what serving stands on that only root or the service manager can
// give.
type system struct {
	state    string // the helper's folder
	self     int    // the account it runs under
	allowed  func() (user string, uid uint32, err error)
	listener func() (net.Listener, error)
	facts    func(ctx context.Context, uid uint32) keywire.Admin
	dial     func(ctx context.Context, network, addr string) (net.Conn, error)
	clock    keyhelper.Clock
}

// serve answers the control socket until ctx is over. Then it ends the
// request that lives and tells the server.
func serve(ctx context.Context, s system) error {
	if err := shut(); err != nil {
		return err
	}
	user, uid, err := s.allowed()
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New("nobody may ask yet: run cadenza-keyhelper allow <user>")
	}
	if err != nil {
		return err
	}
	if s.self == 0 || int64(s.self) == int64(uid) {
		return errors.New("it has to run under an account of its own, neither root's nor the one of the user who may ask")
	}
	l, err := s.listener()
	if err != nil {
		return err
	}
	defer l.Close()
	kept, err := pairing.Load(s.state, user)
	if err != nil {
		return err
	}
	clock := s.clock
	open := &openRequests{clock: clock, all: map[string]*openRequest{}}
	id := signer{kept, open}
	relay := teller{permit.New(id, serverClient()), open}
	m := grant.NewManager(grant.Deps{
		ID: id, Relay: relay, Issue: leaf.Issue, Secret: memory.New, Clock: clock,
		Watch: func(ctx context.Context, g *keyhelper.Grant) keyhelper.Permit {
			open.known(g.ID)
			return permit.Watch(ctx, relay, g, clock)
		},
		Facts: func(ctx context.Context) keywire.Admin { return s.facts(ctx, uid) },
		Gate: func(ctx context.Context, c net.Conn, g *keyhelper.Grant) error {
			return gate.Serve(ctx, c, g, gate.Deps{Swap: swap.New(), Clock: clock, Dial: s.dial})
		},
	})
	err = control.Serve(ctx, l, uid, m)
	open.wait(lastWords)
	return err
}

// shut keeps what this process holds out of core files and logs, and makes
// sure a key will find locked memory: better no helper than one that fails
// once somebody has sent a key.
func shut() error {
	log.SetOutput(io.Discard) // Go's HTTP client writes there what a server sent
	if err := memory.Harden(); err != nil {
		return err
	}
	probe, err := memory.New(1)
	if err != nil {
		return err
	}
	probe.Wipe()
	return nil
}

// serverClient reaches the person's own server, which may have a private
// address. It takes no proxy from the environment.
func serverClient() *http.Client {
	return &http.Client{Transport: &http.Transport{
		DialContext:            (&net.Dialer{Timeout: reachTime}).DialContext,
		TLSHandshakeTimeout:    reachTime,
		MaxResponseHeaderBytes: maxHeader,
		MaxIdleConnsPerHost:    1,
		IdleConnTimeout:        time.Minute,
	}}
}
