package main

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// oneOpen is a helper that just signed a request, and the server it tells.
func oneOpen(t *testing.T) (o *openRequests, server *keytest.Relay, clock *keytest.Clock) {
	t.Helper()
	clock = keytest.NewClock(time.Unix(1_800_000_000, 0))
	o = &openRequests{clock: clock, all: map[string]*openRequest{}}
	id := keytest.NewIdentity(1)
	home := keywire.Context{Server: "https://cadenza.example", Account: "o_1", Machine: "m_1"}
	v, _ := keytest.Example(id, home, clock.Now(), keytest.Story{})
	signer{id, o}.Sign(keywire.PrefixPair, []byte(v["pair"].(string)))
	signer{id, o}.Sign(keywire.PrefixStatement, []byte(v["check"].(string)))
	if !o.none() {
		t.Fatal("a pairing or a statement counts as a request")
	}
	signer{id, o}.Sign(keywire.PrefixRequest, []byte(v["request"].(string)))
	if o.none() {
		t.Fatal("the signed request is not open")
	}
	return o, &keytest.Relay{ID: v["id"].(string), Reply: keyhelper.CheckReply{State: "live"}}, clock
}

func TestARequestIsOpenUntilTheServerKnowsItsEnd(t *testing.T) {
	for name, c := range map[string]struct {
		known bool
		call  func(teller, string) error
		reply keyhelper.CheckReply
		err   error
		open  bool
	}{
		"told":                       {call: end},
		"not reached":                {call: end, err: errors.New("no way there"), open: true},
		"unknown, may still come":    {call: end, err: keyhelper.ErrGone, open: true},
		"unknown after the wait":     {call: end, err: keyhelper.ErrGone, known: true},
		"goes on":                    {call: check, known: true, reply: keyhelper.CheckReply{State: "live"}, open: true},
		"the server closed it":       {call: check, known: true, reply: keyhelper.CheckReply{State: "closed"}},
		"the server doesn't know it": {call: check, known: true, err: keyhelper.ErrGone},
		"no answer":                  {call: check, known: true, err: errors.New("no way there"), open: true},
	} {
		o, server, _ := oneOpen(t)
		server.Reply, server.Err = c.reply, c.err
		if c.known {
			o.known(server.ID)
		}
		if err := c.call(teller{server, o}, server.ID); !errors.Is(err, c.err) {
			t.Errorf("%s: the answer became %v", name, err)
		}
		if o.none() == c.open {
			t.Errorf("%s: open is %v, want %v", name, !c.open, c.open)
		}
	}
}

func end(r teller, id string) error { return r.End(context.Background(), id, "exit", 0, 0) }

func check(r teller, id string) error {
	_, err := r.Check(context.Background(), id, 0, 0)
	return err
}

// A server that was never reached closes a request by itself. The list doesn't
// grow for as long as the helper runs.
func TestAnOldRequestIsForgotten(t *testing.T) {
	o, _, clock := oneOpen(t)
	if forgotten < 11*time.Minute {
		t.Errorf("forgotten after %v, and the server closes it only after eleven minutes", forgotten)
	}
	clock.Move(0, forgotten-time.Second)
	if o.none() {
		t.Error("forgotten while the server may hold it open")
	}
	clock.Move(0, time.Second)
	o.add("kr_next")
	if len(o.all) != 1 {
		t.Errorf("%d are kept, want the new one", len(o.all))
	}
	clock.Move(0, forgotten)
	if !o.none() {
		t.Error("an old request holds the end of the helper")
	}
}

func TestTheHelperWaitsForTheLastWordsButNotForEver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o, server, _ := oneOpen(t)
		began := time.Now()
		if o.wait(lastWords); time.Since(began) != lastWords {
			t.Errorf("gave up after %v, want %v", time.Since(began), lastWords)
		}
		began = time.Now()
		time.AfterFunc(time.Second, func() { _ = end(teller{server, o}, server.ID) })
		if o.wait(lastWords); time.Since(began) > time.Second+lookEvery {
			t.Errorf("waited %v for an end told after a second", time.Since(began))
		}
	})
	if lastWords >= 10*time.Second {
		t.Error("the service manager kills the helper before it gives up")
	}
}
