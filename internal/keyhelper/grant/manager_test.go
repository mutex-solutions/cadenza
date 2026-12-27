package grant_test

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/grant"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

type nopConn struct{ net.Conn }

func (nopConn) Close() error { return nil }

// Every talk of the control socket goes with this helper as it is written.
func TestEveryTalk(t *testing.T) {
	for _, talk := range keytest.Talks() {
		t.Run(talk.Name, func(t *testing.T) {
			alone(t, func(t *testing.T, w *world) {
				v := keytest.Values{"server": home.Server, "account": home.Account, "machine": home.Machine, "helper": w.id.ID()}
				if strings.Contains(talk.Given, "belongs to nobody") {
					w.id = keytest.NewIdentity(1)
					w.restart()
				}
				if strings.Contains(talk.Given, "disk is full") {
					w.id.SaveErr = errors.New("no space left")
				}
				conns, request := map[string]*conn{}, ""
				err := talk.Replay(v, func(on string, m keywire.Control) keywire.Reply {
					if conns[on] == nil {
						conns[on] = w.connect()
					}
					c := conns[on]
					if m.Op != "wait" {
						r := w.m.Do(c.ctx, m)
						if r.Request != "" {
							request = r.Request
						}
						return r
					}
					reply := c.waiting(m.ID)
					switch talk.Name {
					case "refused":
						w.permit.Finish(keyhelper.Ending{Reason: "refused", Closed: true})
					case "agents turn out to be administrators":
						w.admin(keywire.AdminYes)
						fallthrough
					default:
						w.permit.sealed <- seal(t, request)
					}
					return <-reply
				})
				if err != nil {
					t.Error(err)
				}
			})
		})
	}
}

// The request says what the helper knows, and only the last three fields what
// the agent says. Every request has a name and a key of its own.
func TestTheRequestIsSignedByTheHelper(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.admin(keywire.AdminUnknown)
		seen := map[string]bool{}
		for range 3 {
			c := w.connect()
			reply := w.m.Do(c.ctx, keywire.Control{Op: "ask", ID: "kr_mine", Profile: "npm", Server: "https://other.example", Account: "o_other", Machine: "m_other",
				SaysAgent: "Claude Code", SaysTask: `Release "shop"`, SaysWhy: "read"})
			r := signedRequest(t, w, reply)
			wantHelpersWords(t, w, r)
			if r.SaysAgent != "Claude Code" || r.SaysTask != `Release "shop"` || r.SaysWhy != "read" {
				t.Errorf("%+v", r)
			}
			if seen[r.ID] || seen[string(r.Key)] {
				t.Error("a name or a key is used twice")
			}
			seen[r.ID], seen[string(r.Key)] = true, true
			c.do("end", r.ID)
		}
	})
}

// signedRequest is the request of an ask the helper signed.
func signedRequest(t *testing.T, w *world, reply keywire.Reply) keywire.Request {
	t.Helper()
	sig, err := keywire.FromBase64(reply.Sig)
	if err != nil {
		t.Fatal(err)
	}
	if err := keywire.Verify(w.id.Public(), keywire.PrefixRequest, keywire.Signed{Body: []byte(reply.Request), Sig: sig}); err != nil {
		t.Error(err)
	}
	r, err := keywire.ParseRequest([]byte(reply.Request))
	if err != nil || r.ID != reply.ID {
		t.Fatalf("%+v, %v", r, err)
	}
	return r
}

func wantHelpersWords(t *testing.T, w *world, r keywire.Request) {
	t.Helper()
	p := keywire.Profiles()[0]
	if (keywire.Context{Server: r.Server, Account: r.Account, Machine: r.Machine}) != home || r.Helper != w.id.ID() || r.Admin != keywire.AdminUnknown {
		t.Errorf("%+v", r)
	}
	if r.Profile != "npm" || r.Address != p.Address || strings.Join(r.Methods, " ") != "GET HEAD" || r.Fields[0] != p.Fields()[0] {
		t.Errorf("%+v", r)
	}
	if r.Asked != time.Now().Unix() || r.Deadline != r.Asked+600 {
		t.Errorf("asked %d until %d", r.Asked, r.Deadline)
	}
}

func TestWhatCannotBeAsked(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		for name, m := range map[string]keywire.Control{
			"no profile":        {Op: "ask"},
			"another profile":   {Op: "ask", Profile: "NPM"},
			"a hidden letter":   {Op: "ask", Profile: "npm", SaysWhy: "a\u202eb"},
			"broken text":       {Op: "ask", Profile: "npm", SaysTask: "\xff"},
			"a word too long":   {Op: "ask", Profile: "npm", SaysAgent: strings.Repeat("a", 201)},
			"far too much":      {Op: "ask", Profile: "npm", SaysAgent: strings.Repeat("a", 5000)},
			"no such operation": {Op: "sign"},
			"no operation":      {},
		} {
			wantWhy(t, name, w.m.Do(t.Context(), m), false, "failed")
		}
		for _, op := range []string{"wait", "open", "end"} {
			wantWhy(t, op+" without a request", w.connect().do(op, ""), false, "closed")
		}
		w.wantFree()
	})
}

// The key goes into the grant and nowhere else; the program gets a pass.
func TestTheProgramGetsAPass(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		var name string
		var from, to time.Time
		w.issue = func(n string, f, u time.Time) (tls.Certificate, []byte, error) {
			name, from, to = n, f, u
			return keytest.Issue(n, f, u)
		}
		passes := map[string]bool{}
		for range 2 {
			c := w.connect()
			asked, waited := c.live()
			wantWhy(t, "wait", waited, true, "")
			if passes[waited.Pass] || !isPass(waited.Pass) {
				t.Errorf("pass %q", waited.Pass)
			}
			passes[waited.Pass] = true
			g := w.grant
			if string(g.Key.Bytes()) != realKey || g.Pass != waited.Pass || g.ID != asked.ID || len(g.Leaf.Certificate) == 0 || g.Permit == nil {
				t.Errorf("%+v", g)
			}
			if name != "registry.npmjs.org" || !from.Equal(g.Asked.Add(-time.Minute)) || !to.Equal(g.Deadline) {
				t.Errorf("a certificate for %s from %v to %v", name, from, to)
			}
			c.do("end", asked.ID)
			w.wantWiped()
			if g.Pass != "" || g.Leaf.PrivateKey != nil {
				t.Error("the pass or its certificate outlives the request")
			}
		}
	})
}

func isPass(s string) bool {
	rest, ok := strings.CutPrefix(s, "cdzpass_")
	raw, err := keywire.FromBase64(rest)
	return ok && err == nil && len(raw) == 32
}

// Whatever comes instead of a proper answer ends the request, and what was
// opened by then is wiped.
func TestAnAnswerThatDoesNotOpen(t *testing.T) {
	bad := errors.New("broken")
	each(t, map[string]struct {
		change func(w *world)
		answer func(sealed []byte) []byte
	}{
		"nothing":      {nil, func([]byte) []byte { return nil }},
		"half of it":   {nil, func(b []byte) []byte { return b[:1080] }},
		"one bit":      {nil, func(b []byte) []byte { b[2000] ^= 1; return b }},
		"no memory":    {func(w *world) { w.secret = func(int) (keyhelper.Secret, error) { return nil, bad } }, nil},
		"small memory": {func(w *world) { w.secret = sized(w, -1) }, nil},
		"large memory": {func(w *world) { w.secret = sized(w, 1) }, nil},
		"no certificate": {func(w *world) {
			w.issue = func(string, time.Time, time.Time) (tls.Certificate, []byte, error) {
				return tls.Certificate{}, nil, bad
			}
		}, nil},
	}, func(t *testing.T, w *world, x struct {
		change func(w *world)
		answer func(sealed []byte) []byte
	}) {
		if x.change != nil {
			x.change(w)
		}
		c := w.connect()
		asked := c.mustAsk()
		reply, sealed := c.waiting(asked.ID), seal(t, asked.Request)
		if x.answer != nil {
			sealed = x.answer(sealed)
		}
		w.permit.sealed <- sealed
		wantWhy(t, "wait", <-reply, false, "lost")
		wantWhy(t, "open", w.connect().do("open", asked.ID), false, "closed")
		w.wantEnds("lost")
		for _, s := range w.secrets {
			if !s.Wiped {
				t.Error("a key is left")
			}
		}
	})
}

func sized(w *world, more int) func(int) (keyhelper.Secret, error) {
	return func(n int) (keyhelper.Secret, error) {
		s := &keytest.Secret{Value: make([]byte, n+more)}
		w.secrets = append(w.secrets, s)
		return s, nil
	}
}

// An answer is for one request: its key opens no other.
func TestAnAnswerForAnotherRequest(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		first := w.connect()
		old := first.mustAsk()
		first.do("end", old.ID)
		c := w.connect()
		asked := c.mustAsk()
		reply := c.waiting(asked.ID)
		w.permit.sealed <- seal(t, old.Request)
		wantWhy(t, "wait", <-reply, false, "lost")
	})
}

// Only the connection that asked waits, and once. Nobody opens before the key
// is here.
func TestWaitIsForTheOneThatAsked(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		c, other := w.connect(), w.connect()
		asked := c.mustAsk()
		wantWhy(t, "another connection", other.do("wait", asked.ID), false, "closed")
		wantWhy(t, "another request", c.do("wait", "kr_other"), false, "closed")
		reply := c.waiting(asked.ID)
		wantWhy(t, "a second wait", c.do("wait", asked.ID), false, "closed")
		wantWhy(t, "open before the key", other.do("open", asked.ID), false, "closed")
		if err := w.m.Open(t.Context(), asked.ID, nopConn{}); err == nil {
			t.Error("a connection is let in before the key")
		}
		w.permit.sealed <- seal(t, asked.Request)
		wantWhy(t, "wait", <-reply, true, "")
		wantWhy(t, "open", other.do("open", asked.ID), true, "")
		wantWhy(t, "open another", other.do("open", "kr_other"), false, "closed")
		if err := w.m.Open(t.Context(), "kr_other", nopConn{}); err == nil {
			t.Error("a connection is let in to another request")
		}
	})
}

// The program hears the word of whoever ended it, and only a word. A leave
// that will bring no answer is not an answer.
func TestTheServerSaysWhyItEnded(t *testing.T) {
	each(t, map[string]struct {
		ending keyhelper.Ending
		why    string
		told   []string
	}{
		"stopped":         {keyhelper.Ending{Reason: "stop"}, "stop", []string{"stop"}},
		"closed already":  {keyhelper.Ending{Reason: "expired", Closed: true}, "expired", nil},
		"unknown there":   {keyhelper.Ending{Reason: "gone", Closed: true}, "gone", nil},
		"no word":         {keyhelper.Ending{Closed: true}, "closed", nil},
		"screen commands": {keyhelper.Ending{Reason: "\x1b[2Jstop", Closed: true}, "closed", nil},
		"too much":        {keyhelper.Ending{Reason: strings.Repeat("a", 33), Closed: true}, "closed", nil},
	}, func(t *testing.T, w *world, x struct {
		ending keyhelper.Ending
		why    string
		told   []string
	}) {
		c := w.connect()
		asked := c.mustAsk()
		reply := c.waiting(asked.ID)
		close(w.permit.sealed)
		synctest.Wait()
		w.permit.Finish(x.ending)
		wantWhy(t, "wait", <-reply, false, x.why)
		w.wantEnds(x.told...)
		wantWhy(t, "end", c.do("end", asked.ID), true, x.why)
	})
}

// silent is a leave that ends without a word.
type silent struct{ *permit }

func (silent) Ended() <-chan keyhelper.Ending {
	c := make(chan keyhelper.Ending)
	close(c)
	return c
}

func TestALeaveThatEndsWithoutAWord(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		m := grant.NewManager(grant.Deps{ID: w.id, Relay: w, Clock: w.clock,
			Facts: func(context.Context) keywire.Admin { return keywire.AdminNo },
			Watch: func(ctx context.Context, g *keyhelper.Grant) keyhelper.Permit {
				return silent{w.watch(ctx, g).(*permit)}
			}})
		asked := m.Do(t.Context(), keywire.Control{Op: "ask", Profile: "npm"})
		wantWhy(t, "wait", m.Do(t.Context(), keywire.Control{Op: "wait", ID: asked.ID}), false, "lost")
		w.wantEnds("lost")
	})
}

func TestPairing(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.id = keytest.NewIdentity(1)
		w.restart()
		pair := func(c keywire.Context) keywire.Reply {
			return w.m.Do(t.Context(), keywire.Control{Op: "pair", Server: c.Server, Account: c.Account, Machine: c.Machine})
		}
		plain, elsewhere := home, home
		plain.Server, elsewhere.Machine = "http://cadenza.example", "m_other"
		wantWhy(t, "http", pair(plain), false, "not_https")
		w.id.SaveErr = errors.New("no space left on /var/lib/x")
		wantWhy(t, "a full disk", pair(home), false, "failed")
		wantWhy(t, "ask", w.connect().ask(), false, "not_paired")
		w.id.SaveErr = nil
		for range 2 {
			r := pair(home)
			wantWhy(t, "pair", r, true, "")
			p, err := keywire.ParsePair([]byte(r.Statement))
			if err != nil || p.Context != home {
				t.Errorf("%+v, %v", p, err)
			}
			sig, _ := keywire.FromBase64(r.Sig)
			if err := keywire.Verify(p.Public, keywire.PrefixPair, keywire.Signed{Body: []byte(r.Statement), Sig: sig}); err != nil {
				t.Error(err)
			}
		}
		wantWhy(t, "another computer", pair(elsewhere), false, "paired")
		wantWhy(t, "http, when paired", pair(plain), false, "not_https")
	})
}

// The program's bytes go through the gate, and the connection is closed after.
func TestOpenCarriesOneConnection(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		bad := errors.New("the program went away")
		w.gate = func(_ context.Context, c net.Conn, g *keyhelper.Grant) error {
			if string(g.Key.Bytes()) != realKey {
				t.Error("the gate has no key")
			}
			if _, err := c.Write([]byte("hi")); err != nil {
				t.Error(err)
			}
			return bad
		}
		c := w.connect()
		asked, _ := c.live()
		theirs, done := w.open(asked.ID)
		if got, err := io.ReadAll(theirs); string(got) != "hi" || err != nil {
			t.Errorf("%q, %v", got, err)
		}
		if err := <-done; !errors.Is(err, bad) {
			t.Error(err)
		}
		w.wantEnds()
		wantWhy(t, "the request goes on", w.connect().do("open", asked.ID), true, "")
	})
}
