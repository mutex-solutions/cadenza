package grant_test

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// Everything that ends a request does so while the program uses the key and
// while it doesn't, frees the place without the server, and wipes the key.
func TestEveryWayToEnd(t *testing.T) {
	for _, busy := range []bool{false, true} {
		each(t, map[string]struct {
			how  func(c *conn, id string)
			why  string
			told bool
		}{
			"the program is done": {func(c *conn, id string) { go c.do("end", id) }, "exit", true},
			"the program is gone": {func(c *conn, _ string) { c.close() }, "exit", true},
			"stopped":             {func(c *conn, _ string) { c.w.permit.Finish(keyhelper.Ending{Reason: "stop"}) }, "stop", true},
			"closed": {func(c *conn, _ string) {
				c.w.permit.Finish(keyhelper.Ending{Reason: "unconfirmed", Closed: true})
			}, "unconfirmed", false},
			"the time is up": {func(c *conn, _ string) { c.w.clock.add(time.Hour, time.Hour); time.Sleep(time.Second) }, "deadline", true},
		}, func(t *testing.T, w *world, x struct {
			how  func(c *conn, id string)
			why  string
			told bool
		}) {
			w.server = func(ctx context.Context, _ int) error { <-ctx.Done(); return ctx.Err() } // it never answers
			w.gate = func(ctx context.Context, c net.Conn, _ *keyhelper.Grant) error {
				_, err := io.ReadAll(c) // knows nothing of ctx
				if err == nil || ctx.Err() == nil {
					t.Errorf("the connection ended by itself: %v, %v", err, ctx.Err())
				}
				return err
			}
			c := w.connect()
			asked, _ := c.live()
			var done <-chan error
			if busy {
				_, done = w.open(asked.ID)
			}
			x.how(c, asked.ID)
			synctest.Wait()
			w.wantWiped()
			if busy {
				select {
				case err := <-done:
					if err == nil {
						t.Error("the connection ended well")
					}
				default:
					t.Error("the connection is still open")
				}
			}
			if w.permit.ctx.Err() == nil {
				t.Error("the loop that asks the server still runs")
			}
			wantWhy(t, "open", w.connect().do("open", asked.ID), false, "closed")
			var want []string
			if x.told {
				want = []string{x.why}
			}
			w.wantEnds(want...)
			w.wantFree()
		})
	}
}

// A reply may still be searched for the key when the request ends. The key
// stays until that is over, and so does the place.
func TestTheKeyIsWipedAfterItsLastReader(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		cut, release := make(chan struct{}), make(chan struct{})
		w.gate = func(ctx context.Context, _ net.Conn, g *keyhelper.Grant) error {
			done, err := g.Use.Start(ctx, ctx)
			if err != nil {
				return err
			}
			<-ctx.Done()
			close(cut)
			<-release
			if string(g.Key.Bytes()) != realKey {
				t.Error("the key is gone while a reply is searched for it")
			}
			done(200)
			return nil
		}
		c := w.connect()
		asked, _ := c.live()
		w.open(asked.ID)
		w.permit.Finish(keyhelper.Ending{Reason: "stop"})
		<-cut
		synctest.Wait()
		if w.secrets[0].Wiped {
			t.Error("wiped under a reader")
		}
		wantWhy(t, "ask", w.connect().ask(), false, "busy")
		wantWhy(t, "open", w.connect().do("open", asked.ID), false, "closed")
		if err := w.m.Open(t.Context(), asked.ID, nopConn{}); err == nil {
			t.Error("a connection is let in while the request ends")
		}
		w.wantEnds()
		close(release)
		synctest.Wait()
		w.wantWiped()
		if got := w.ends(); len(got) != 1 || got[0].Uses != 1 || got[0].Last != 200 {
			t.Errorf("told %+v, want the reply that came last", got)
		}
	})
}

// The gate finds the key in a reply: the request is over for every connection.
func TestAReplyWithTheKeyEndsTheRequest(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		found := make(chan struct{})
		w.gate = func(ctx context.Context, _ net.Conn, _ *keyhelper.Grant) error {
			select {
			case <-found:
				return keyhelper.ErrEcho
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		c := w.connect()
		asked, _ := c.live()
		_, one := w.open(asked.ID)
		_, two := w.open(asked.ID)
		found <- struct{}{}
		if a, b := <-one, <-two; errors.Is(a, keyhelper.ErrEcho) == errors.Is(b, keyhelper.ErrEcho) {
			t.Errorf("one finds the key and the other is cut: %v, %v", a, b)
		}
		w.wantEnds("echo")
		w.wantWiped()
		wantWhy(t, "end", c.do("end", asked.ID), true, "echo")
	})
}

// The connection of the adapter closes: its request to the service is given
// up, and the grant goes on.
func TestAClosedConnectionStopsItsOwnWork(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.gate = func(ctx context.Context, _ net.Conn, _ *keyhelper.Grant) error { <-ctx.Done(); return ctx.Err() }
		c := w.connect()
		asked, _ := c.live()
		mine, _ := net.Pipe()
		adapter, out := w.connect(), make(chan error, 1)
		go func() { out <- w.m.Open(adapter.ctx, asked.ID, mine) }()
		synctest.Wait()
		adapter.close()
		synctest.Wait()
		select {
		case err := <-out:
			if err == nil {
				t.Error("it ended well")
			}
		default:
			t.Error("the work goes on for nobody")
			c.do("end", asked.ID)
		}
		w.wantEnds()
	})
}

// The program goes away between ask and wait, or while it waits.
func TestTheRequestLivesAsLongAsItsConnection(t *testing.T) {
	for _, state := range []string{"asked", "waiting"} {
		each(t, map[string]string{state: state}, func(t *testing.T, w *world, state string) {
			c := w.connect()
			id := c.mustAsk().ID
			var reply <-chan keywire.Reply
			if state == "waiting" {
				reply = c.waiting(id)
			}
			c.close()
			synctest.Wait()
			if reply != nil {
				wantWhy(t, "wait", <-reply, false, "exit")
			}
			w.wantEnds("exit")
			w.wantFree()
		})
	}
}

// Each connection hears of its own request, once, also after another one asked
// and finished. Any other hears nothing and ends nothing.
func TestTheResultIsKeptForItsConnection(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.gate = func(ctx context.Context, _ net.Conn, g *keyhelper.Grant) error {
			for _, status := range []int{200, 404} {
				done, err := g.Use.Start(ctx, ctx)
				if err != nil {
					return err
				}
				done(status)
			}
			return nil
		}
		a, b := w.connect(), w.connect()
		first, _ := a.live()
		_, done := w.open(first.ID)
		if err := <-done; err != nil {
			t.Error(err)
		}
		w.permit.Finish(keyhelper.Ending{Reason: "stop"})
		synctest.Wait()

		second, _ := b.live()
		wantWhy(t, "end by another", a.do("end", second.ID), false, "closed")
		wantWhy(t, "the second lives", a.do("open", second.ID), true, "")
		wantWhy(t, "the second's end", b.do("end", second.ID), true, "exit")
		wantWhy(t, "the first, to another", b.do("end", first.ID), false, "closed")

		got := a.do("end", first.ID)
		wantWhy(t, "the first's end", got, true, "stop")
		if got.Uses != 2 || got.Last != 404 {
			t.Errorf("%d uses, last %d", got.Uses, got.Last)
		}
		wantWhy(t, "asked again", a.do("end", first.ID), false, "closed")

		// The connection's next request takes the place of its last result.
		third := a.mustAsk()
		a.do("end", third.ID)
		fourth := a.mustAsk()
		w.clock.add(time.Hour, time.Hour)
		time.Sleep(time.Second)
		synctest.Wait()
		fifth := a.mustAsk()
		wantWhy(t, "the fourth, while the fifth lives", a.do("end", fourth.ID), true, "deadline")
		wantWhy(t, "the fifth", a.do("end", fifth.ID), true, "exit")
	})
}

// A connection that closed leaves nothing behind.
func TestAClosedConnectionIsForgotten(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		c := w.connect()
		asked := c.mustAsk()
		c.waiting(asked.ID)
		w.permit.Finish(keyhelper.Ending{Reason: "refused", Closed: true})
		synctest.Wait()
		c.close()
		synctest.Wait()
		wantWhy(t, "end", c.do("end", asked.ID), false, "closed")
	})
}

// The end comes while the key is being put into its place. Then the program
// gets no pass, and what was put there is wiped.
func TestAnEndWhileTheKeyIsUnpacked(t *testing.T) {
	for _, during := range []string{"memory", "certificate"} {
		alone(t, func(t *testing.T, w *world) {
			stop := func(at string) {
				if at == during {
					w.permit.Finish(keyhelper.Ending{Reason: "stop"})
					synctest.Wait()
				}
			}
			var s *keytest.Secret
			w.secret = func(n int) (keyhelper.Secret, error) {
				stop("memory")
				s = &keytest.Secret{Value: make([]byte, n)}
				return s, nil
			}
			w.issue = func(name string, from, to time.Time) (tls.Certificate, []byte, error) {
				stop("certificate")
				return keytest.Issue(name, from, to)
			}
			c := w.connect()
			asked := c.mustAsk()
			reply := c.waiting(asked.ID)
			w.permit.sealed <- seal(t, asked.Request)
			wantWhy(t, during, <-reply, false, "stop")
			if s == nil || !s.Wiped {
				t.Errorf("%s: the key is not wiped", during)
			}
			w.wantEnds("stop")
		})
	}
}
