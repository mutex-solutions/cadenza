package grant_test

import (
	"context"
	"errors"
	"net"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/grant"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// Many programs ask, use, stop and go away at the same time, in real time.
// There is never more than one key, and in the end there is none.
func TestACrowd(t *testing.T) {
	id := keytest.NewIdentity(1)
	if _, err := id.Pair(home); err != nil {
		t.Fatal(err)
	}
	var keys, served, watched atomic.Int32
	var bodies sync.Map // the signed request by its id
	secret := func(n int) (keyhelper.Secret, error) {
		if keys.Add(1) != 1 {
			t.Error("two keys at once")
		}
		return &counted{Secret: keytest.Secret{Value: make([]byte, n)}, keys: &keys}, nil
	}
	watch := func(ctx context.Context, g *keyhelper.Grant) keyhelper.Permit {
		body, _ := bodies.Load(g.ID)
		p := keytest.NewPermit(seal(t, body.(string)))
		p.Allow()
		context.AfterFunc(ctx, p.Pause)
		if watched.Add(1)%3 == 0 {
			go p.Finish(keyhelper.Ending{Reason: "stop"})
		}
		return p
	}
	gate := func(ctx context.Context, _ net.Conn, g *keyhelper.Grant) error {
		done, err := g.Use.Start(ctx, ctx)
		if err != nil {
			return err
		}
		defer done(200)
		if string(g.Key.Bytes()) != realKey {
			t.Error("another key")
		}
		if served.Add(1)%7 == 0 {
			return keyhelper.ErrEcho
		}
		return nil
	}
	m := grant.NewManager(grant.Deps{ID: id, Relay: nowhere{}, Watch: watch, Issue: keytest.Issue, Secret: secret, Clock: grant.NewClock(), Gate: gate,
		Facts: func(context.Context) keywire.Admin { return keywire.AdminNo }})

	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			for round := range 40 {
				oneOfMany(t, m, &bodies, round)
			}
		})
	}
	all.Wait()
	wantNoKeys(t, m, &keys)
	if served.Load() == 0 {
		t.Error("nobody used a key")
	}
}

// The last request may still be ending; the place is free once its key is gone.
func wantNoKeys(t *testing.T, m *grant.Manager, keys *atomic.Int32) {
	t.Helper()
	for !m.Do(t.Context(), keywire.Control{Op: "ask", Profile: "npm"}).OK {
		runtime.Gosched()
	}
	if n := keys.Load(); n != 0 {
		t.Errorf("%d keys are left", n)
	}
}

// oneOfMany asks until it gets the place, then uses the key on six connections.
// It ends the request while they run, or goes away after the ask.
func oneOfMany(t *testing.T, m *grant.Manager, bodies *sync.Map, round int) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := m.Do(ctx, keywire.Control{Op: "ask", Profile: "npm"})
	for !r.OK {
		// Another has the place. Not asking again would let one of them take it while all others run out of rounds.
		runtime.Gosched()
		r = m.Do(ctx, keywire.Control{Op: "ask", Profile: "npm"})
	}
	bodies.Store(r.ID, r.Request)
	if round%5 == 0 || !m.Do(ctx, keywire.Control{Op: "wait", ID: r.ID}).OK {
		return
	}
	var opened sync.WaitGroup
	defer opened.Wait()
	for range 6 {
		opened.Go(func() { _ = m.Open(t.Context(), r.ID, nopConn{}) })
	}
	if round%2 == 0 {
		opened.Wait()
	}
	if e := m.Do(ctx, keywire.Control{Op: "end", ID: r.ID}); !e.OK {
		t.Errorf("end: %+v", e)
	}
}

type counted struct {
	keytest.Secret
	keys *atomic.Int32
}

func (c *counted) Wipe() {
	c.Secret.Wipe()
	c.keys.Add(-1)
}

type nowhere struct{}

func (nowhere) Check(context.Context, string, int, int) (keyhelper.CheckReply, error) {
	return keyhelper.CheckReply{}, errors.New("not here")
}
func (nowhere) End(context.Context, string, string, int, int) error { return nil }

// Whatever a program says, it gets a request every reader takes, or a plain no.
func FuzzAsk(f *testing.F) {
	f.Add("ask", "npm", "Claude Code", "Release", "read \"it\"")
	f.Add("ask", "npm", "\\", "\u202e", "\xff")
	f.Add("wait", "", "", "", "")
	id := keytest.NewIdentity(1)
	if _, err := id.Pair(home); err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, op, profile, agent, task, why string) {
		m := grant.NewManager(grant.Deps{ID: id, Relay: nowhere{}, Clock: grant.NewClock(),
			Facts: func(context.Context) keywire.Admin { return keywire.AdminNo }})
		r := m.Do(t.Context(), keywire.Control{Op: op, ID: agent, Profile: profile, SaysAgent: agent, SaysTask: task, SaysWhy: why})
		if op != "ask" || !r.OK {
			if r.Request != "" || r.Pass != "" {
				t.Errorf("%+v", r)
			}
			return
		}
		q, err := keywire.ParseRequest([]byte(r.Request))
		if err != nil || q.SaysAgent != agent || q.SaysTask != task || q.SaysWhy != why || q.Server != home.Server || q.ID != r.ID {
			t.Errorf("%+v, %v", q, err)
		}
		m.Do(t.Context(), keywire.Control{Op: "end", ID: r.ID})
	})
}

// Whatever a server sends for an answer opens nothing and leaves nothing.
func FuzzAnswer(f *testing.F) {
	f.Add([]byte{}, "stop")
	f.Add(make([]byte, 2160), "\x1b[2J")
	id := keytest.NewIdentity(1)
	if _, err := id.Pair(home); err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, answer []byte, result string) {
		var p *keytest.Permit
		m := grant.NewManager(grant.Deps{ID: id, Relay: nowhere{}, Clock: grant.NewClock(),
			Watch: func(context.Context, *keyhelper.Grant) keyhelper.Permit { p = keytest.NewPermit(answer); return p },
			Facts: func(context.Context) keywire.Admin {
				if p != nil && len(result) > 0 {
					p.Finish(keyhelper.Ending{Reason: result, Closed: true})
				}
				return keywire.AdminNo
			},
			Secret: func(int) (keyhelper.Secret, error) { t.Error("it opened"); return nil, errDown }})
		asked := m.Do(t.Context(), keywire.Control{Op: "ask", Profile: "npm"})
		r := m.Do(t.Context(), keywire.Control{Op: "wait", ID: asked.ID})
		if r.OK || r.Why == "" || len(r.Why) > 32 || r.Pass != "" {
			t.Errorf("%+v", r)
		}
		for _, c := range r.Why {
			if c != '_' && (c < 'a' || c > 'z') {
				t.Errorf("why %q", r.Why)
			}
		}
	})
}
